// Package credentials separates persistent secrets from ordinary JSON settings.
package credentials

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const sealed = "protected_credentials"

var fields = []string{"server_key", "access_code", "static_code", "proxy_url", "identity_seed"}

func Save(path string, value any) error {
	forgetOld := forget(path)
	committed := false
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var doc map[string]json.RawMessage
	if err = json.Unmarshal(data, &doc); err != nil {
		return err
	}
	secrets := map[string]json.RawMessage{}
	for _, key := range fields {
		if raw := doc[key]; len(raw) > 0 && string(raw) != `""` {
			secrets[key] = raw
		}
		delete(doc, key)
	}
	if len(secrets) > 0 {
		raw, err := json.Marshal(secrets)
		if err != nil {
			return err
		}
		ref, err := protect(raw, doc["server"])
		if err != nil {
			return err
		}
		defer func() {
			if !committed {
				clearEntry(ref, doc["server"])
			}
		}()
		doc[sealed], _ = json.Marshal(ref)
	}
	data, err = json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	committed = true
	forgetOld()
	return nil
}

func Remove(path string) error {
	forgetOld := forget(path)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	forgetOld()
	return nil
}

// Load migrates legacy plaintext only after a successful decode.
func Load(path string, data []byte, value any) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	migrate := false
	if raw, ok := doc[sealed]; ok {
		var ref string
		if err := json.Unmarshal(raw, &ref); err != nil {
			return err
		}
		plain, err := unprotect(ref, doc["server"])
		if err != nil {
			return errors.New("无法解锁本机凭据，请使用原系统账户或重新配置")
		}
		var secrets map[string]json.RawMessage
		if err = json.Unmarshal(plain, &secrets); err != nil {
			return err
		}
		for _, k := range fields {
			delete(doc, k)
			if v, ok := secrets[k]; ok {
				doc[k] = v
			}
		}
		data, err = json.Marshal(doc)
		if err != nil {
			return err
		}
	} else {
		for _, k := range fields {
			if v := doc[k]; len(v) > 0 && string(v) != `""` {
				migrate = true
			}
		}
	}
	if err := json.Unmarshal(data, value); err != nil {
		return err
	}
	if migrate {
		return Save(path, value)
	}
	return nil
}
