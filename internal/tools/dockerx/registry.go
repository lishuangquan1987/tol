package dockerx

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// RegistryBearer 是 Docker Registry v2 返回的 Bearer 认证挑战参数。
// Realm 是换 token 的地址，Service / Scope 原样作为查询参数传回。
type RegistryBearer struct {
	Realm   string
	Service string
	Scope   string
}

// ParseBearerChallenge 解析形如
//
//	Bearer realm="https://host/token",service="host",scope="repository:library/nginx:pull"
//
// 的 WWW-Authenticate 头。只处理 Bearer 方案；格式不完整时返回 false。
func ParseBearerChallenge(header string) (RegistryBearer, bool) {
	header = strings.TrimSpace(header)
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return RegistryBearer{}, false
	}
	params := make(map[string]string, 3)
	rest := header[len(prefix):]
	for {
		rest = strings.TrimLeft(rest, " \t,")
		if rest == "" {
			break
		}
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			return RegistryBearer{}, false
		}
		key := strings.ToLower(strings.TrimSpace(rest[:eq]))
		rest = rest[eq+1:]
		var value string
		if strings.HasPrefix(rest, `"`) {
			rest = rest[1:]
			end := strings.IndexByte(rest, '"')
			if end < 0 {
				return RegistryBearer{}, false
			}
			value = rest[:end]
			rest = rest[end+1:]
		} else {
			end := strings.IndexByte(rest, ',')
			if end < 0 {
				value = strings.TrimSpace(rest)
				rest = ""
			} else {
				value = strings.TrimSpace(rest[:end])
				rest = rest[end+1:]
			}
		}
		params[key] = value
	}
	realm := strings.TrimSpace(params["realm"])
	if realm == "" {
		return RegistryBearer{}, false
	}
	return RegistryBearer{
		Realm:   realm,
		Service: strings.TrimSpace(params["service"]),
		Scope:   strings.TrimSpace(params["scope"]),
	}, true
}

// ParseRegistryToken 解析匿名 pull token（Docker Hub 兼容字段 token，部分镜像站
// 使用 access_token）。只返回 token 字符串，不把 token 写入错误信息。
func ParseRegistryToken(body []byte) (string, error) {
	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("dockerx: decode registry token: %w", err)
	}
	if token := strings.TrimSpace(payload.Token); token != "" {
		return token, nil
	}
	if token := strings.TrimSpace(payload.AccessToken); token != "" {
		return token, nil
	}
	return "", errors.New("dockerx: registry token response has no token")
}

// RegistryPlatform 是 manifest index 中某个平台条目的平台描述。
type RegistryPlatform struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Variant      string `json:"variant,omitempty"`
}

// RegistryDescriptor 是 manifest index 条目或镜像层描述。
type RegistryDescriptor struct {
	MediaType string           `json:"mediaType,omitempty"`
	Digest    string           `json:"digest"`
	Size      int64            `json:"size,omitempty"`
	Platform  RegistryPlatform `json:"platform,omitempty"`
}

// RegistryManifest 是 Registry v2 manifest / OCI index 的公共字段。
// 镜像索引有 Manifests；单平台镜像 manifest 有 Layers。
type RegistryManifest struct {
	MediaType string               `json:"mediaType"`
	Manifests []RegistryDescriptor `json:"manifests"`
	Layers    []RegistryDescriptor `json:"layers"`
}

// ParseRegistryManifest 解析 Registry v2 manifest / OCI image index。调用方负责
// 限制响应体大小；这里只做结构校验，不接受空对象。
func ParseRegistryManifest(body []byte) (RegistryManifest, error) {
	if len(body) == 0 {
		return RegistryManifest{}, errors.New("dockerx: empty registry manifest")
	}
	var m RegistryManifest
	if err := json.Unmarshal(body, &m); err != nil {
		return RegistryManifest{}, fmt.Errorf("dockerx: decode registry manifest: %w", err)
	}
	if m.MediaType == "" && len(m.Manifests) == 0 && len(m.Layers) == 0 {
		return RegistryManifest{}, errors.New("dockerx: registry manifest has no mediaType, manifests, or layers")
	}
	return m, nil
}

func validRegistryDigest(digest string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(digest, prefix) || len(digest) != len(prefix)+64 {
		return false
	}
	for _, c := range digest[len(prefix):] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// PickRegistryManifest 在 index 中选本机架构（linux/<arch>）的子 manifest；
// 找不到精确匹配时退回第一个带 digest 的非 unknown 条目，避免只支持一种架构的
// 镜像站在测速时被直接判死。attestation（unknown/unknown）不参与选择。
func PickRegistryManifest(m RegistryManifest, arch string) (RegistryDescriptor, bool) {
	arch = strings.ToLower(strings.TrimSpace(arch))
	var fallback RegistryDescriptor
	hasFallback := false
	for _, d := range m.Manifests {
		if !validRegistryDigest(d.Digest) {
			continue
		}
		osName := strings.ToLower(d.Platform.OS)
		archName := strings.ToLower(d.Platform.Architecture)
		if osName == "unknown" && (archName == "" || archName == "unknown") {
			continue
		}
		if !hasFallback {
			fallback, hasFallback = d, true
		}
		if arch != "" && (osName == "" || osName == "linux") && archName == arch {
			return d, true
		}
	}
	return fallback, hasFallback
}

// PickRegistryLayer 选最大的有效层做吞吐采样：大层在中途停住的概率更高，也能
// 更准确反映该镜像站的实际下载速度。没有尺寸时仍取第一个有效层。
func PickRegistryLayer(m RegistryManifest) (RegistryDescriptor, bool) {
	var best RegistryDescriptor
	found := false
	for _, layer := range m.Layers {
		if !validRegistryDigest(layer.Digest) {
			continue
		}
		if !found || layer.Size > best.Size {
			best, found = layer, true
		}
	}
	return best, found
}
