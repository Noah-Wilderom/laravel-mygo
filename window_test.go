package desktop

import (
	"testing"

	"go.laravel.com/crypt"
)

func TestInstalledKeySurvivesRelaunch(t *testing.T) {
	t.Setenv("APP_KEY", "")
	read := func(dir string) string {
		t.Helper()
		env, err := installedEnv(dir)
		if err != nil {
			t.Fatal(err)
		}
		key := env.String("APP_KEY", "")
		if _, err := crypt.New(key, crypt.AES256CBC); err != nil {
			t.Fatal(err)
		}
		return key
	}
	dir := t.TempDir()
	first := read(dir)
	if read(dir) != first || read(t.TempDir()) == first {
		t.Fatal("expected one stable key per installation")
	}
	override := crypt.GenerateKey(crypt.AES256CBC)
	t.Setenv("APP_KEY", override)
	if read(dir) != override {
		t.Fatal("ignored configured key")
	}
}
