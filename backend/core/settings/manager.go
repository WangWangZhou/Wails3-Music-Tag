package settings

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// Manager 持有当前生效的设置，并负责把它原子地写回磁盘。
//
// 语义要求（接口文档第 9 章）：Update 返回生效后的全量设置；
// 持久化失败必须回滚内存值——不允许出现"界面显示已改、实际没存"。
type Manager struct {
	mu     sync.Mutex
	path   string
	cur    model.Settings
	logger *slog.Logger
	// seq 是设置的修改代数，每次成功保存后自增。
	//
	// 存在的理由是让"依赖设置的组件"能廉价地判断是否需要重新应用：
	// 逐字段比对比设置本身还贵，而且 Providers.Enabled 是 map，不可比较。
	seq uint64
}

// Open 读取配置文件；文件不存在时写出一份带注释的默认配置。
// 文件损坏时不阻断启动：留档后用默认值继续跑，用户至少能进得去界面。
func Open(path string, logger *slog.Logger) (*Manager, error) {
	m := &Manager{path: path, cur: Defaults(), logger: logger}

	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if writeErr := atomicWrite(path, defaultFile(m.cur)); writeErr != nil && logger != nil {
			logger.Warn("默认设置文件写入失败", "error", writeErr)
		}
		return m, nil
	}
	if err != nil {
		return nil, model.WrapError(model.CodePermission, path, "无法读取设置文件", err)
	}

	s, decodeErr := decode(raw)
	if decodeErr != nil {
		backup := quarantine(path)
		if logger != nil {
			logger.Warn("设置文件损坏，已回退默认值", "backup", backup, "error", decodeErr)
		}
		m.cur = Defaults()
		if writeErr := atomicWrite(path, defaultFile(m.cur)); writeErr != nil && logger != nil {
			logger.Warn("重建默认设置文件失败", "error", writeErr)
		}
		return m, nil
	}

	needMigration := s.Version < CurrentVersion
	// 文件里没有 match 段时也要写一次：内存里已经用默认值兜底，
	// 但不落盘的话用户手改配置时看不到这一块，也只能靠默认值猜当前策略。
	// 版本号已是最新但缺这一段的配置正好落在这种情况上。
	needMatchPatch := s.Match.Fields == nil
	m.cur = Normalize(s)
	if needMigration || needMatchPatch {
		// 迁移结果必须落盘：只改内存里的版本号，下次启动还会再迁移一次，
		// 用户这次启动后勾选的源会被无声地重置掉。
		// 匹配策略同理：v4 把默认勾选收敛为「封面 + 歌词」，磁盘上不覆盖
		// 的话，下次启动读到旧的全勾选配置就白改了。
		out, err := patchFile(raw, map[string]any{
			"version": CurrentVersion,
			"providers": map[string]any{
				"enabled": m.cur.Providers.Enabled,
			},
			"match": map[string]any{
				"fields":           m.cur.Match.Fields,
				"skipInstrumental": m.cur.Match.SkipInstrumental,
			},
		})
		if err != nil {
			if logger != nil {
				logger.Warn("迁移结果写入失败", "error", err)
			}
		} else if err := atomicWrite(m.path, out); err != nil && logger != nil {
			logger.Warn("迁移结果落盘失败", "error", err)
		}
	}
	return m, nil
}

// Path 返回配置文件位置，设置页需要展示给用户。
func (m *Manager) Path() string {
	return m.path
}

// Get 返回当前设置的深拷贝，调用方修改不会影响内部状态。
func (m *Manager) Get() model.Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return clone(m.cur)
}

// Update 应用一份局部补丁（只含要改的键），返回生效后的全量设置。
func (m *Manager) Update(patch map[string]any) (model.Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(patch) == 0 {
		return clone(m.cur), nil
	}

	merged, err := mergeInto(m.cur, patch)
	if err != nil {
		return model.Settings{}, err
	}
	// 先校验再归一：越界的值应当直接报错，而不是被悄悄改成合法值，
	// 否则前端会以为设置生效了，实际存的是另一个数。
	if err := Validate(merged); err != nil {
		return model.Settings{}, err
	}
	next := Normalize(merged)

	raw, err := m.readRawLocked()
	if err != nil {
		return model.Settings{}, err
	}
	out, err := patchFile(raw, patch)
	if err != nil {
		return model.Settings{}, err
	}
	if err := atomicWrite(m.path, out); err != nil {
		// 写盘失败：内存保持旧值，返回错误，界面上的修改不会"假装成功"。
		return model.Settings{}, err
	}

	m.cur = next
	// 只有真正写盘成功才推进代数：写失败时代数不变，
	// 下游不会误以为"新配置已经生效"。
	m.seq++
	return clone(next), nil
}

// Seq 返回设置的修改代数。同一个代数意味着内容从未变过。
func (m *Manager) Seq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq
}

// Reset 恢复默认设置。group 为空表示全部重置，
// 否则只重置指定分组（例如只把在线源恢复默认）。
func (m *Manager) Reset(group string) (model.Settings, error) {
	defaults := Defaults()
	all, err := toMap(defaults)
	if err != nil {
		return model.Settings{}, err
	}

	patch := all
	if group != "" {
		value, ok := all[group]
		if !ok {
			return model.Settings{}, model.NewError(model.CodeInvalidInput, group, "未知的设置分组")
		}
		patch = map[string]any{group: value}
	}
	return m.Update(patch)
}

// readRawLocked 读当前文件内容；文件缺失时用默认模板兜底，
// 保证 patchFile 总有一个可解析的语法树。
func (m *Manager) readRawLocked() ([]byte, error) {
	raw, err := os.ReadFile(m.path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultFile(m.cur), nil
	}
	if err != nil {
		return nil, model.WrapError(model.CodePermission, m.path, "无法读取设置文件", err)
	}
	return raw, nil
}

func clone(s model.Settings) model.Settings {
	data, err := json.Marshal(s)
	if err != nil {
		return s
	}
	var out model.Settings
	if err := json.Unmarshal(data, &out); err != nil {
		return s
	}
	return out
}

func toMap(s model.Settings) (map[string]any, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, model.WrapError(model.CodeInternal, "settings", "设置无法序列化", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, model.WrapError(model.CodeInternal, "settings", "设置无法转换为映射", err)
	}
	return out, nil
}

// mergeInto 把补丁深合并进当前设置。
//
// 深合并而不是整体替换：前端只发用户改过的项，
// 若整体替换，未提交的分组会被零值覆盖（例如语言变成空串）。
func mergeInto(cur model.Settings, patch map[string]any) (model.Settings, error) {
	base, err := toMap(cur)
	if err != nil {
		return model.Settings{}, err
	}
	merged := mergeMaps(base, patch)

	data, err := json.Marshal(merged)
	if err != nil {
		return model.Settings{}, model.WrapError(model.CodeInternal, "settings", "合并后的设置无法序列化", err)
	}
	var out model.Settings
	if err := json.Unmarshal(data, &out); err != nil {
		return model.Settings{}, model.WrapError(model.CodeInvalidInput, "settings", "设置字段类型不正确", err)
	}
	return out, nil
}

func mergeMaps(dst, src map[string]any) map[string]any {
	out := make(map[string]any, len(dst)+len(src))
	for k, v := range dst {
		out[k] = v
	}
	for k, v := range src {
		childSrc, srcIsMap := v.(map[string]any)
		childDst, dstIsMap := out[k].(map[string]any)
		if srcIsMap && dstIsMap {
			out[k] = mergeMaps(childDst, childSrc)
			continue
		}
		out[k] = v
	}
	return out
}
