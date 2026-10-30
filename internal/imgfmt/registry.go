package imgfmt

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	mu       sync.RWMutex
	byName   = map[string]Format{}
	byExt    = map[string]string{} // ".jpg" -> "jpeg"
	encoders = map[string]Encoder{}
	decoders = map[string]Decoder{}
)

// Register 注册一种格式及其编解码器；enc 或 dec 为 nil 表示不支持对应能力。
// 在 init 中调用，参数不合法时 panic（编程错误）。
func Register(f Format, enc Encoder, dec Decoder) {
	if f.Name == "" {
		panic("imgfmt: 注册的格式缺少 Name")
	}
	if len(f.Extensions) == 0 {
		panic("imgfmt: 格式 " + f.Name + " 缺少 Extensions")
	}
	if f.Encodable && enc == nil {
		panic("imgfmt: 格式 " + f.Name + " 声明可编码但未提供 Encoder")
	}
	if f.Decodable && dec == nil {
		panic("imgfmt: 格式 " + f.Name + " 声明可解码但未提供 Decoder")
	}

	mu.Lock()
	defer mu.Unlock()
	if _, dup := byName[f.Name]; dup {
		panic("imgfmt: 格式重复注册: " + f.Name)
	}
	for _, ext := range f.Extensions {
		ext = strings.ToLower(ext)
		if owner, dup := byExt[ext]; dup {
			panic(fmt.Sprintf("imgfmt: 扩展名 %s 已被格式 %s 注册", ext, owner))
		}
		byExt[ext] = f.Name
	}
	byName[f.Name] = f
	if f.Encodable {
		encoders[f.Name] = enc
	}
	if f.Decodable {
		decoders[f.Name] = dec
	}
}

// Formats 按名称排序返回全部格式（顺序稳定，不依赖文件编译顺序）。
func Formats() []Format {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Format, 0, len(byName))
	for _, f := range byName {
		out = append(out, f)
	}
	sortFormats(out)
	return out
}

// EncodableFormats 按名称排序返回可编码的格式。
func EncodableFormats() []Format {
	mu.RLock()
	defer mu.RUnlock()
	var out []Format
	for _, f := range byName {
		if f.Encodable {
			out = append(out, f)
		}
	}
	sortFormats(out)
	return out
}

func sortFormats(fs []Format) {
	sort.Slice(fs, func(i, j int) bool { return fs[i].Name < fs[j].Name })
}

// ByName 按规范名查找格式。
func ByName(name string) (Format, bool) {
	mu.RLock()
	defer mu.RUnlock()
	f, ok := byName[strings.ToLower(name)]
	return f, ok
}

// ByExtension 按文件扩展名（大小写不敏感，如 ".JPG"）查找格式，找不到返回 false。
func ByExtension(ext string) (Format, bool) {
	mu.RLock()
	defer mu.RUnlock()
	name, ok := byExt[strings.ToLower(ext)]
	if !ok {
		return Format{}, false
	}
	return byName[name], true
}

// EncoderOf 返回指定格式的编码器。
func EncoderOf(name string) (Encoder, error) {
	mu.RLock()
	defer mu.RUnlock()
	enc, ok := encoders[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("格式 %q 不支持编码", name)
	}
	return enc, nil
}

// DecoderOf 返回指定格式的解码器。
func DecoderOf(name string) (Decoder, error) {
	mu.RLock()
	defer mu.RUnlock()
	dec, ok := decoders[strings.ToLower(name)]
	if !ok {
		return nil, fmt.Errorf("格式 %q 不支持解码", name)
	}
	return dec, nil
}
