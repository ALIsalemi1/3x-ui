package database

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const resellerPasswordPrefix = "v1:"

var resellerPasswordKeyPath atomic.Value // string, set when the database opens

func initResellerPasswords(dbPath string) error {
	keyPath := strings.TrimSpace(os.Getenv("XUI_RESELLER_PASSWORD_KEY_FILE"))
	if keyPath == "" {
		keyPath = filepath.Join(filepath.Dir(dbPath), "reseller-password.key")
	}
	resellerPasswordKeyPath.Store(keyPath)

	var legacy []model.User
	if err := db.Select("id", "password", "reseller_password").
		Where("role = ? AND reseller_password <> ''", "reseller").Find(&legacy).Error; err != nil {
		return errors.New("could not load legacy reseller passwords")
	}
	if len(legacy) == 0 {
		return nil
	}
	aead, err := resellerPasswordCipher(true)
	if err != nil {
		return err
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if !IsPostgres() {
			// Clear the old contents of updated SQLite cells instead of leaving
			// the former password bytes in free space copied by online backups.
			if err := tx.Exec("PRAGMA secure_delete = ON").Error; err != nil {
				return errors.New("could not enable SQLite secure deletion for password migration")
			}
		}
		for _, user := range legacy {
			encrypted := sealResellerPassword(aead, user.Password, user.ResellerPassword)
			update := tx.Session(&gorm.Session{Logger: tx.Logger.LogMode(logger.Silent)}).Model(&model.User{}).
				Where("id = ? AND role = ? AND password = ? AND reseller_password = ?", user.Id, "reseller", user.Password, user.ResellerPassword).
				Updates(map[string]any{"reseller_password_cipher": encrypted, "reseller_password": ""})
			if update.Error != nil {
				return errors.New("could not encrypt stored reseller passwords")
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if !IsPostgres() && sqliteJournalMode() == "WAL" {
		var busy, frames, checkpointed int
		if err := db.Raw("PRAGMA wal_checkpoint(TRUNCATE)").Row().Scan(&busy, &frames, &checkpointed); err != nil || busy != 0 {
			return errors.New("password rows were encrypted but the SQLite journal could not be truncated")
		}
	}
	return nil
}

func EncryptResellerPassword(hash, password string) (string, error) {
	aead, err := resellerPasswordCipher(true)
	if err != nil {
		return "", err
	}
	return sealResellerPassword(aead, hash, password), nil
}

func sealResellerPassword(aead cipher.AEAD, hash, password string) string {
	sealed := aead.Seal(nil, nil, []byte(password), []byte("reseller-password/"+hash))
	return resellerPasswordPrefix + base64.RawStdEncoding.EncodeToString(sealed)
}

func DecryptResellerPassword(hash, stored string) (string, error) {
	data, ok := strings.CutPrefix(stored, resellerPasswordPrefix)
	if !ok {
		return "", errors.New("unsupported reseller password ciphertext")
	}
	aead, err := resellerPasswordCipher(false)
	if err != nil {
		return "", err
	}
	sealed, err := base64.RawStdEncoding.DecodeString(data)
	if err != nil {
		return "", errors.New("invalid reseller password ciphertext")
	}
	plain, err := aead.Open(nil, nil, sealed, []byte("reseller-password/"+hash))
	if err != nil {
		return "", errors.New("cannot decrypt reseller password with this key")
	}
	return string(plain), nil
}

func resellerPasswordCipher(create bool) (cipher.AEAD, error) {
	keyPath, _ := resellerPasswordKeyPath.Load().(string)
	if keyPath == "" {
		return nil, errors.New("reseller password key path is unavailable")
	}
	key, err := readResellerPasswordKey(keyPath)
	if errors.Is(err, os.ErrNotExist) && create {
		var count int64
		if err := db.Model(&model.User{}).Where("reseller_password_cipher <> ''").Count(&count).Error; err != nil {
			return nil, errors.New("could not check existing encrypted reseller passwords")
		}
		if count == 0 {
			if err := createResellerPasswordKey(keyPath); err != nil && !errors.Is(err, os.ErrExist) {
				return nil, err
			}
		}
		// A concurrent writer may have published the key since our first read.
		key, err = readResellerPasswordKey(keyPath)
		if count > 0 && errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("reseller password key is missing for encrypted records")
		}
	}
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func readResellerPasswordKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) || info.Size() != 32 {
		return nil, errors.New("reseller password key must be a private 32-byte file")
	}
	return os.ReadFile(path)
}

// Publish a synced file atomically without replacing a key created by another process.
func createResellerPasswordKey(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".reseller-password-key-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(key[:]); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Link(file.Name(), path); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer folder.Close()
	return folder.Sync()
}
