package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
)

// cacheEntry 用 size + mtime 作为失效依据。
// 只用路径做键会在用户替换同名文件后继续沿用旧属性，
// 而 size+mtime 变化的概率足够低，是性价比最高的判断方式。
type cacheEntry struct {
	Size  int64           `json:"size"`
	MTime int64           `json:"mtime"`
	Props model.AudioProps `json:"props"`
}

type cacheFile struct {
	Version int                   `json:"version"`
	Entries map[string]cacheEntry `json:"entries"`
}

// ProbeCache 是属性探测结果的落盘缓存。
//
// 为什么不直接上 SQLite：M1 只需要一张 path -> props 的映射，
// JSON 足够；引入数据库会把 M1 拖成"先选型再开工"。等到 M6 做历史快照时
// 再统一迁移，那时才有真正的多表关系需求。
type ProbeCache struct {
	mu      sync.Mutex
	path    string
	entries map[string]cacheEntry
	dirty   bool
}

func LoadProbeCache(path string) *ProbeCache {
	c := &ProbeCache{path: path, entries: make(map[string]cacheEntry)}
	data, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	var cf cacheFile
	if err := json.Unmarshal(data, &cf); err != nil {
		// 缓存损坏不影响使用，直接当空缓存重建。
		return c
	}
	if cf.Entries != nil {
		c.entries = cf.Entries
	}
	return c
}

func (c *ProbeCache) Get(key string, size, mtime int64) (model.AudioProps, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || e.Size != size || e.MTime != mtime {
		return model.AudioProps{}, false
	}
	return e.Props, true
}

func (c *ProbeCache) Put(key string, size, mtime int64, props model.AudioProps) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = cacheEntry{Size: size, MTime: mtime, Props: props}
	c.dirty = true
}

// Move 在文件改名后迁移缓存键。
// 不迁移的话，改名会让这首歌在下次扫描时重新解析一遍属性，
// 而且旧键会永久留在 JSON 里成为垃圾。
func (c *ProbeCache) Move(oldKey, newKey string) {
	if oldKey == newKey {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[oldKey]
	if !ok {
		return
	}
	delete(c.entries, oldKey)
	c.entries[newKey] = e
	c.dirty = true
}

// Delete 移除一个缓存键。
func (c *ProbeCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[key]; !ok {
		return
	}
	delete(c.entries, key)
	c.dirty = true
}

// Save 落盘。先写临时文件再 rename，避免进程被杀时留下半个 JSON。
func (c *ProbeCache) Save() error {
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return nil
	}
	entries := c.entries
	c.dirty = false
	c.mu.Unlock()

	data, err := json.Marshal(cacheFile{Version: 1, Entries: entries})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
