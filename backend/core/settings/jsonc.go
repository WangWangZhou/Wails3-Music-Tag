package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tailscale/hujson"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// decode 把 JSONC 文本解析成设置结构。
//
// 先 Standardize 再交给 encoding/json：hujson 的语法树适合保留注释，
// 但把整棵树手写成结构体既啰嗦又容易漏字段，解析交给标准库更可靠。
func decode(raw []byte) (model.Settings, error) {
	standard, err := hujson.Standardize(raw)
	if err != nil {
		return model.Settings{}, model.WrapError(model.CodeInvalidInput, "settings", "配置文件不是合法的 JSONC", err)
	}
	var s model.Settings
	if err := json.Unmarshal(standard, &s); err != nil {
		return model.Settings{}, model.WrapError(model.CodeInvalidInput, "settings", "配置文件字段类型不正确", err)
	}
	return s, nil
}

// patchFile 在保留注释的前提下，把 patch 里的叶子值写进 JSONC 文本。
//
// 只改被修改的节点，是最关键的一点：整份重新序列化会让用户手写的
// 注释全部消失，而配置文件允许手改正是选 JSONC 的理由。
func patchFile(raw []byte, patch map[string]any) ([]byte, error) {
	root, err := hujson.Parse(raw)
	if err != nil {
		return nil, model.WrapError(model.CodeInvalidInput, "settings", "配置文件不是合法的 JSONC", err)
	}
	if err := applyObject(&root, "", patch); err != nil {
		return nil, err
	}
	// 刻意不调用 Format：它会把整份文件重排成 tab 缩进并展开数组，
	// 用户手写的排版会被整体推翻。只改被修改的节点、其余字节原样保留，
	// 才符合"这个文件是给人看的"这一前提。
	return root.Pack(), nil
}

// applyObject 递归处理一层对象。
func applyObject(root *hujson.Value, ptr string, patch map[string]any) error {
	// 排序后处理：连续追加多个新成员时顺序才是稳定的，
	// 否则同一份 patch 两次执行会得到不同的文件内容。
	keys := make([]string, 0, len(patch))
	for k := range patch {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		child := patch[key]
		childPtr := ptr + "/" + escapePointer(key)

		if target := root.Find(childPtr); target != nil {
			if nested, ok := child.(map[string]any); ok {
				// 已有对象继续往里走，保留该组内部的注释。
				if err := applyObject(root, childPtr, nested); err != nil {
					return err
				}
				continue
			}
			if err := replaceValue(target, child); err != nil {
				return err
			}
			continue
		}

		parent := root
		if ptr != "" {
			parent = root.Find(ptr)
		}
		if parent == nil {
			continue
		}
		obj, ok := parent.Value.(*hujson.Object)
		if !ok {
			// 结构被用户改坏了（例如把对象写成了数组）：
			// 跳过这一项，让 Normalize 用默认值兜底，而不是让保存整体失败。
			continue
		}
		member, err := buildMember(key, child, depthOf(childPtr))
		if err != nil {
			return err
		}
		obj.Members = append(obj.Members, member)
	}
	return nil
}

// replaceValue 用新值替换已有节点，但保留它前后的空白与注释。
func replaceValue(target *hujson.Value, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return model.WrapError(model.CodeInvalidInput, "settings", "设置值无法序列化", err)
	}
	parsed, err := hujson.Parse(encoded)
	if err != nil {
		return model.WrapError(model.CodeInvalidInput, "settings", "设置值无法写入配置文件", err)
	}
	parsed.BeforeExtra = target.BeforeExtra
	parsed.AfterExtra = target.AfterExtra
	*target = parsed
	return nil
}

// buildMember 构造一个新的对象成员。
//
// 缩进必须自己补：Pack 会在成员之间自动加逗号，但不会凭空插入换行，
// 少了 BeforeExtra 新字段就会和上一行粘在一起。
func buildMember(key string, value any, depth int) (hujson.ObjectMember, error) {
	val, err := buildValue(value, depth)
	if err != nil {
		return hujson.ObjectMember{}, err
	}
	// 冒号后的空格要自己补：Pack 只输出 "name" 与值本身，
	// 少了这个空格就会出现 "key":"value" 这种和全文风格不一致的写法。
	if len(val.BeforeExtra) == 0 {
		val.BeforeExtra = hujson.Extra(" ")
	}
	name := hujson.Value{
		Value:       hujson.String(key),
		BeforeExtra: hujson.Extra("\n" + indent(depth)),
	}
	return hujson.ObjectMember{Name: name, Value: val}, nil
}

// buildValue 把 Go 值转成语法树节点。
func buildValue(value any, depth int) (hujson.Value, error) {
	switch v := value.(type) {
	case map[string]any:
		obj := &hujson.Object{}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			member, err := buildMember(k, v[k], depth+1)
			if err != nil {
				return hujson.Value{}, err
			}
			obj.Members = append(obj.Members, member)
		}
		obj.AfterExtra = hujson.Extra("\n" + indent(depth))
		return hujson.Value{Value: obj}, nil

	case []any:
		arr := &hujson.Array{}
		for _, item := range v {
			val, err := buildValue(item, depth)
			if err != nil {
				return hujson.Value{}, err
			}
			val.BeforeExtra = hujson.Extra("\n" + indent(depth+1))
			arr.Elements = append(arr.Elements, hujson.ArrayElement(val))
		}
		arr.AfterExtra = hujson.Extra("\n" + indent(depth))
		return hujson.Value{Value: arr}, nil
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return hujson.Value{}, model.WrapError(model.CodeInvalidInput, "settings", "设置值无法序列化", err)
	}
	parsed, err := hujson.Parse(encoded)
	if err != nil {
		return hujson.Value{}, model.WrapError(model.CodeInvalidInput, "settings", "设置值无法写入配置文件", err)
	}
	return parsed, nil
}

func depthOf(ptr string) int {
	if ptr == "" {
		return 0
	}
	return strings.Count(ptr, "/")
}

func indent(depth int) string {
	return strings.Repeat("  ", depth)
}

// escapePointer 按 RFC 6901 转义成员名。
func escapePointer(s string) string {
	s = strings.ReplaceAll(s, "~", "~0")
	return strings.ReplaceAll(s, "/", "~1")
}

// atomicWrite 用同目录临时文件 + fsync + rename 替换配置文件。
// 任何一步失败都不会留下半写的配置。
func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.WrapError(model.CodePermission, path, "无法创建设置目录", err)
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return model.WrapError(model.CodePermission, path, "无法创建设置临时文件", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return model.WrapError(model.CodePermission, path, "写入设置临时文件失败", err)
	}
	// 先同步到磁盘再改名：断电时宁可留下临时文件，也不要留下空配置。
	if err := tmp.Sync(); err != nil {
		cleanup()
		return model.WrapError(model.CodePermission, path, "设置文件同步失败", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return model.WrapError(model.CodePermission, path, "关闭设置临时文件失败", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return model.WrapError(model.CodePermission, path, "替换设置文件失败", err)
	}
	return nil
}

// quarantine 把损坏的配置改名留档，然后按默认值启动。
//
// 不能直接删除：用户可能是手改时写错了括号，改名后他还能找回
// 自己填过的 API Key，而直接删掉就真的没了。
func quarantine(path string) string {
	stamp := fmt.Sprintf("bad-%d", os.Getpid())
	target := path + "." + stamp
	if err := os.Rename(path, target); err != nil {
		return ""
	}
	return target
}
