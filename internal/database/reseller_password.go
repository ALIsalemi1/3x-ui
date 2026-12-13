package database

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// restoreResellerPasswords converts existing v13.3.37 ciphertext when its
// original key is available. Regular password operations do not use the key.
func restoreResellerPasswords(dbPath string) error {
	var users []model.User
	if err := db.Select("id", "password", "reseller_password_cipher").
		Where("role = ? AND COALESCE(reseller_password, '') = '' AND reseller_password_cipher <> ''", "reseller").
		Find(&users).Error; err != nil {
		return errors.New("could not load encrypted reseller passwords")
	}
	if len(users) == 0 {
		return nil
	}

	keyPath := strings.TrimSpace(os.Getenv("XUI_RESELLER_PASSWORD_KEY_FILE"))
	if keyPath == "" {
		keyPath = filepath.Join(filepath.Dir(dbPath), "reseller-password.key")
	}
	aead, err := legacyResellerPasswordCipher(keyPath)
	if err != nil {
		return err
	}

	silent := db.Session(&gorm.Session{Logger: db.Logger.LogMode(logger.Silent)})
	var pending int
	for _, user := range users {
		password, err := openLegacyResellerPassword(aead, user.Password, user.ResellerPasswordCipher)
		if err != nil {
			pending++
			continue
		}
		if err := silent.Model(&model.User{}).
			Where("id = ? AND role = ? AND password = ? AND COALESCE(reseller_password, '') = '' AND reseller_password_cipher = ?",
				user.Id, "reseller", user.Password, user.ResellerPasswordCipher).
			Updates(map[string]any{"reseller_password": password, "reseller_password_cipher": ""}).Error; err != nil {
			pending++
		}
	}
	if pending > 0 {
		return fmt.Errorf("could not recover %d encrypted reseller password(s)", pending)
	}
	return nil
}

func legacyResellerPasswordCipher(path string) (cipher.AEAD, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, errors.New("the previous reseller password key could not be opened")
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) || info.Size() != 32 {
		return nil, errors.New("the previous reseller password key must be a private 32-byte file")
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("the previous reseller password key could not be read")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func openLegacyResellerPassword(aead cipher.AEAD, hash, stored string) (string, error) {
	data, ok := strings.CutPrefix(stored, "v1:")
	if !ok {
		return "", errors.New("unsupported reseller password ciphertext")
	}
	sealed, err := base64.RawStdEncoding.DecodeString(data)
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, nil, sealed, []byte("reseller-password/"+hash))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
