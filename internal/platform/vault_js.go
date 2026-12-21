//go:build js && wasm

package platform

import "github.com/lishuangquan1987/tol/internal/tools/vaultx"

// VaultFilePath / VaultLoad / VaultSave 在浏览器端不可用（没有本地加密文件位置）；
// UI 的 Web 构建已把密码箱动作为 no-op 并显示桌面专属降级页。
func VaultFilePath() (string, error) { return "", ErrUnsupported }

func VaultExists() bool { return false }

func VaultLoad(string) ([]vaultx.Entry, error) { return nil, ErrUnsupported }

func VaultSave(string, []vaultx.Entry) error { return ErrUnsupported }
