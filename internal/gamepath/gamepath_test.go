package gamepath

import "testing"

func TestGameName(t *testing.T) {
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{`D:\SteamLibrary\steamapps\common\Hades\x64\Hades.exe`, "Hades", false},
		{`/home/u/.steam/steamapps/common/Celeste/Celeste`, "Celeste", false},
		{`C:\steamapps\common/Mixed Game\bin\game.exe`, "Mixed Game", false},
		{`C:\steamapps\common\OnlyFolder`, "OnlyFolder", false},
		{`C:\Games\foo.exe`, "", true},
		{`C:\steamapps\common\`, "", true},
	}
	for _, c := range cases {
		got, err := GameName(c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("GameName(%q) = %q, %v; want %q, err=%v", c.in, got, err, c.want, c.wantErr)
		}
	}
}

func TestParentDir(t *testing.T) {
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{`D:\steamapps\common\Hades\x64\Hades.exe`, `D:\steamapps\common\Hades\x64`, false},
		{`/a/b/c`, `/a/b`, false},
		{`C:\dir/file.exe`, `C:\dir`, false},
		{`game.exe`, "", true},
		{`\game.exe`, "", true},
	}
	for _, c := range cases {
		got, err := ParentDir(c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("ParentDir(%q) = %q, %v; want %q, err=%v", c.in, got, err, c.want, c.wantErr)
		}
	}
}
