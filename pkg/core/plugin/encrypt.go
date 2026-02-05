package plugin

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strings"

	"github.com/Nextsummer/rapid-gateway/pkg/core/model"
)

// EncryptPlugin 对 Body 进行 AES-GCM 加密或解密；key 为 base64 或 16/24/32 字节密钥
type EncryptPlugin struct {
	PluginID string
	Key      []byte
	Mode     string // "encrypt" | "decrypt"
}

// NewEncryptPlugin 创建加密插件；keyBase64 为 base64 编码的密钥（16/24/32 字节）
func NewEncryptPlugin(id, keyBase64, mode string) (*EncryptPlugin, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyBase64))
	if err != nil || len(key) != 16 && len(key) != 24 && len(key) != 32 {
		return nil, fmt.Errorf("encrypt plugin: invalid key (need base64 16/24/32 bytes)")
	}
	m := strings.ToLower(strings.TrimSpace(mode))
	if m != "encrypt" && m != "decrypt" {
		m = "encrypt"
	}
	return &EncryptPlugin{PluginID: id, Key: key, Mode: m}, nil
}

// ID 实现 Plugin
func (p *EncryptPlugin) ID() string {
	return p.PluginID
}
func (p *EncryptPlugin) Process(ctx context.Context, req *model.RapidRequest) (*model.RapidRequest, error) {
	if len(req.Body) == 0 {
		return req, nil
	}
	var out []byte
	var err error
	if p.Mode == "encrypt" {
		out, err = p.encrypt(req.Body)
	} else {
		out, err = p.decrypt(req.Body)
	}
	if err != nil {
		return nil, err
	}
	clone := *req
	clone.Body = out
	return &clone, nil
}

func (p *EncryptPlugin) encrypt(plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(p.Key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func (p *EncryptPlugin) decrypt(ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(p.Key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}
