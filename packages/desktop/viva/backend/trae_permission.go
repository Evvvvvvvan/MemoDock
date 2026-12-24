package backend

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errTraePermission = errors.New("无法安全调整 Trae CN 收录目录的授权，请检查全局权限配置。")

// 全局规则也可能用主目录或环境变量表示。无法确定只读范围时，不替用户放宽限制。
func traeRuleCovers(rule, dir string) (bool, error) {
	if rule == "~" || strings.HasPrefix(filepath.ToSlash(rule), "~/") {
		rule = filepath.Join(filepath.Dir(filepath.Dir(dir)), rule[1:])
	} else if strings.HasPrefix(rule, "$") {
		unresolved := false
		rule = os.Expand(rule, func(key string) string {
			value := os.Getenv(key)
			if value == "" {
				unresolved = true
			}
			return value
		})
		if unresolved {
			return false, errTraePermission
		}
	}
	if !filepath.IsAbs(rule) {
		return false, errTraePermission
	}
	rel, err := filepath.Rel(filepath.Clean(rule), dir)
	return err == nil && filepath.IsLocal(rel), nil
}

func traePermissionRules(config M, dir string) (M, string, error) {
	fs := config
	for _, key := range []string{"resourceAuthorization", "filesystem"} {
		if _, ok := fs[key]; !ok {
			fs[key] = M{}
		}
		fs = obj(fs[key])
		if fs == nil {
			return nil, "", errTraePermission
		}
	}
	state := "available"
	for _, key := range []string{"readWrite", "readOnly"} {
		list := array(fs[key])
		if _, ok := fs[key]; ok && list == nil {
			return nil, "", errTraePermission
		}
		for _, item := range list {
			rule, ok := item.(string)
			if !ok {
				return nil, "", errTraePermission
			}
			covers, err := traeRuleCovers(rule, dir)
			if err != nil {
				return nil, "", err
			}
			if covers {
				state = key
			}
		}
	}
	return fs, state, nil
}

// 授权与登记命令分开确认。只在写入列表仍与本机登记的摘要一致时提供撤销。
func (s *service) traePermission(enable *bool) (string, error) {
	if enable != nil && *enable {
		if ok, err := traeHookConfig(s.exe, nil); err != nil || !ok {
			return "", errTraePermission
		}
	}
	configMu.Lock()
	defer configMu.Unlock()
	hooks, dir, err := traePaths()
	if err != nil {
		return "", err
	}
	root := filepath.Dir(hooks)
	permission := filepath.Join(root, "permission")
	for _, folder := range []string{root, permission} {
		if st, err := os.Lstat(folder); os.IsNotExist(err) && enable == nil {
			return "missing", nil
		} else if err != nil || !st.IsDir() {
			return "", errTraePermission
		}
	}
	path := filepath.Join(permission, "global.json")
	config, raw, err := readTraeConfig(path)
	if raw == nil && err == nil && enable == nil {
		return "missing", nil
	}
	if err != nil || raw == nil {
		return "", errTraePermission
	}
	fs, state, err := traePermissionRules(config, dir)
	if err != nil {
		return "", err
	}
	writes := array(fs["readWrite"])
	receipt := filepath.Join(s.Dir, "trae-cn-grant")
	stamp := hash(jsonText(writes))
	saved, err := os.ReadFile(receipt)
	if err != nil && !os.IsNotExist(err) {
		return "", errTraePermission
	}
	if len(writes) > 0 && writes[len(writes)-1] == dir && (string(saved) == stamp || string(saved) == stamp+".new") {
		state = "managed"
	}
	if enable == nil {
		return state, nil
	}
	if *enable {
		if state == "managed" || state == "readWrite" {
			return state, nil
		}
		if state != "available" || ensureTraeDirectory(dir) != nil {
			return "", errTraePermission
		}
		fs["readWrite"] = append(writes, dir)
		stamp = hash(jsonText(fs["readWrite"]))
		// 区分原本没有读写列表和用户明确保留了空列表两种情况。
		if writes == nil {
			stamp += ".new"
		}
		if err := writeAtomic(receipt, []byte(stamp)); err != nil {
			return "", err
		}
	} else {
		if state != "managed" {
			return "", errTraePermission
		}
		if strings.HasSuffix(string(saved), ".new") {
			delete(fs, "readWrite")
		} else {
			fs["readWrite"] = writes[:len(writes)-1]
		}
	}
	if err := saveTraeConfig(path, config, raw); err != nil {
		if *enable {
			return "", errors.Join(errTraePermission, os.Remove(receipt))
		}
		return "", errTraePermission
	}
	if *enable {
		return "managed", nil
	}
	return "available", os.Remove(receipt)
}
