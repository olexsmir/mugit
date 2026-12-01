package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"olexsmir.xyz/x/is"
)

func TestUnmarshal_RepeatableAndArrays(t *testing.T) {
	type target struct {
		Keys  []string `c:"key,rep"`
		Items []string `c:"items"`
	}

	tests := map[string]struct {
		input       string
		keys, items []string
	}{
		"empty slice values": {input: "key =\nitems = # comment\n"},
		"repeated lines": {
			input: "key = key1\nkey = key2\n",
			keys:  []string{"key1", "key2"},
		},
		"comma separated": {
			input: "key = key1,key2\n",
			keys:  []string{"key1", "key2"},
		},
		"comma separated with spaces": {
			input: "key = key1, key2\n",
			keys:  []string{"key1", "key2"},
		},
		"mixed repeatable and comma separated": {
			input: "key = key1\nkey = key2,key3\n",
			keys:  []string{"key1", "key2", "key3"},
		},
		"quoted items with commas and hashes": {
			input: "key = \"ssh-ed25519 AAAA,1 user#host\", 'key2,b' # comment\n",
			keys:  []string{"ssh-ed25519 AAAA,1 user#host", "key2,b"},
		},
		"non-repeatable slice with spaces and trailing comma": {
			input: "items = one, two , three,\n",
			items: []string{"one", "two", "three"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got target
			err := unmarshal([]byte(tt.input), &got)
			is.Err(t, err, nil)
			is.Equal(t, tt.keys, got.Keys)
			is.Equal(t, tt.items, got.Items)
		})
	}
}

func TestUnmarshal_ValuesAndComments(t *testing.T) {
	type target struct {
		Host        string   `c:"host"`
		Port        int      `c:"port"`
		Title       string   `c:"title"`
		Description string   `c:"description"`
		Tag         string   `c:"tag"`
		Enabled     bool     `c:"enabled"`
		Keys        []string `c:"key,rep"`
		EmptyQuoted string   `c:"empty-quoted"`
		EmptyRaw    string   `c:"empty-raw"`
	}

	input := "" +
		"# leading comment\r\n" +
		"\r\n" +
		"  host\t=\texample.com # inline comment\r\n" +
		"port = 9090\t# another comment\r\n" +
		"title = \"hello \\\"world\\\"\\nline2\\t\\\\\"\r\n" +
		"description = 'single \\'quoted\\' \\\\ literal \\n'\r\n" +
		"tag = foo#bar\r\n" +
		"enabled = true\r\n" +
		"key = ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI== user@host\r\n" +
		"empty-quoted = \"\"\r\n" +
		"empty-raw =\r\n"

	var got target
	err := unmarshal([]byte(input), &got)
	is.Err(t, err, nil)

	is.Equal(t, "example.com", got.Host)
	is.Equal(t, 9090, got.Port)
	is.Equal(t, "hello \"world\"\nline2\t\\", got.Title)
	is.Equal(t, `single 'quoted' \ literal \n`, got.Description)
	is.Equal(t, "foo#bar", got.Tag)
	is.Equal(t, true, got.Enabled)
	is.Equal(t, []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI== user@host"}, got.Keys)
	is.Equal(t, "", got.EmptyQuoted)
	is.Equal(t, "", got.EmptyRaw)
}

func TestUnmarshal_Errors(t *testing.T) {
	type target struct {
		Name     string        `c:"name"`
		Port     int           `c:"port"`
		Enabled  bool          `c:"enabled"`
		Interval time.Duration `c:"interval"`
		Items    []string      `c:"items"`
	}

	tests := map[string]struct{ input, err string }{
		"missing equals": {
			input: "name example.com\n",
			err:   "missing '='",
		},
		"empty key": {
			input: "= value\n",
			err:   "empty key",
		},
		"unknown key": {
			input: "unknown-key = 123\n",
			err:   `unknown key "unknown-key"`,
		},
		"duplicate non-repeatable scalar": {
			input: "name = a\nname = b\n",
			err:   `duplicate key "name"`,
		},
		"duplicate non-repeatable slice": {
			input: "items = a\nitems = b\n",
			err:   `duplicate key "items"`,
		},
		"invalid int": {
			input: "port = notanint\n",
			err:   "line 1 (port):",
		},
		"empty int": {
			input: "port =\n",
			err:   "line 1 (port):",
		},
		"invalid bool": {
			input: "enabled = maybe\n",
			err:   "line 1 (enabled):",
		},
		"invalid duration": {
			input: "interval = 5x\n",
			err:   "line 1 (interval):",
		},
		"unterminated double quote": {
			input: "name = \"unterminated\n",
			err:   "unterminated quote",
		},
		"unterminated single quote": {
			input: "name = 'unterminated\n",
			err:   "unterminated quote",
		},
		"invalid escape sequence": {
			input: "name = \"bad\\q\"\n",
			err:   `invalid escape sequence \q`,
		},
		"trailing characters after quote": {
			input: "name = \"ok\" junk\n",
			err:   "unexpected character",
		},
		"trailing characters after quoted array element": {
			input: "items = \"a\" \"b\"\n",
			err:   "unexpected character",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got target
			err := unmarshal([]byte(tt.input), &got)
			is.Err(t, err, tt.err)
		})
	}
}

func TestUnmarshal_CustomStructs(t *testing.T) {
	t.Run("non-string slices and scalar types", func(t *testing.T) {
		type custom struct {
			Nums      []int           `c:"nums,rep"`
			Flags     []bool          `c:"flags"`
			Durations []time.Duration `c:"durations"`
			Ratio     float64         `c:"ratio"`
			Count     uint            `c:"count"`
			Ignored   string          `c:"-"`
			Untagged  string
		}

		input := "nums = 1, 2\nnums = 3\nflags = true,false\ndurations = 1s, 2m\nratio = 1.5\ncount = 42\n"
		var got custom
		err := unmarshal([]byte(input), &got)
		is.Err(t, err, nil)
		is.Equal(t, []int{1, 2, 3}, got.Nums)
		is.Equal(t, []bool{true, false}, got.Flags)
		is.Equal(t, []time.Duration{time.Second, 2 * time.Minute}, got.Durations)
		is.Equal(t, 1.5, got.Ratio)
		is.Equal(t, uint(42), got.Count)
	})

	t.Run("invalid target", func(t *testing.T) {
		type target struct{}
		var s target
		is.Err(t, unmarshal([]byte(""), nil), "non-nil pointer")
		is.Err(t, unmarshal([]byte(""), s), "non-nil pointer")
		is.Err(t, unmarshal([]byte(""), (*target)(nil)), "non-nil pointer")
		n := 1
		is.Err(t, unmarshal([]byte(""), &n), "non-nil pointer")
	})

	t.Run("invalid struct tags", func(t *testing.T) {
		type badRepeatable struct {
			A string `c:"a,rep"`
		}
		is.Err(t, unmarshal([]byte(""), &badRepeatable{}), "requires slice type")

		type badOption struct {
			A string `c:"a,unknown"`
		}
		is.Err(t, unmarshal([]byte(""), &badOption{}), "unknown conf tag option")

		type dupTag struct {
			A, B string `c:"dup"`
		}
		is.Err(t, unmarshal([]byte(""), &dupTag{}), "duplicate conf tag")

		type emptyTag struct {
			A string `c:",rep"`
		}
		is.Err(t, unmarshal([]byte(""), &emptyTag{}), "empty conf tag name")
	})
}

func BenchmarkUnmarshalConfig(b *testing.B) {
	input, err := os.ReadFile(filepath.Join("testdata", "test_config"))
	is.Err(b, err, nil)

	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		var cfg Config
		if err := unmarshal(input, &cfg); err != nil {
			b.Fatal(err)
		}
	}
}
