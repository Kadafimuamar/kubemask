package kubemask

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompactComparison(t *testing.T) {
	input := sample(t)
	for _, tc := range []struct {
		data    string
		opts    Options
		policy  Changes
		missing bool
	}{
		{input, Options{}, Changes{}, false},
		{strings.Replace(input, "release: payments-v2", "layer: payments-v2", 1), Options{}, Changes{IncludeMissing: true}, true},
		{strings.Replace(input, "app: payments", "app: payments-v1", 1), Options{Pod: "checkout-prod/payments-v2-7d9c6f84b5-k8m2p"}, Changes{MaxChanges: 2}, false},
	} {
		x, err := ReproduceWith(strings.NewReader(tc.data), tc.opts, tc.policy)
		if err != nil {
			t.Fatal(err)
		}
		b, err := x.Compact()
		if err != nil || !json.Valid([]byte(b)) || strings.Contains(b, "payments") || strings.Contains(b, "null") != tc.missing {
			t.Fatal(err, b)
		}
		var c struct{ Labels [][]*string }
		if err := json.Unmarshal([]byte(b), &c); err != nil || len(c.Labels) != 2 {
			t.Fatal(err, b)
		}
		var differences int
		for _, row := range c.Labels {
			if len(row) != 3 || row[0] == nil || row[1] == nil {
				t.Fatal(b)
			}
			if row[2] == nil || *row[2] != *row[1] {
				differences++
			}
		}
		if differences != max(tc.policy.MaxChanges, 1) {
			t.Fatal(b)
		}
		if tc.policy.MaxChanges == 2 && *c.Labels[0][1] != *c.Labels[1][1] {
			t.Fatal("lost equality")
		}
	}
	if _, err := (Example{}).Compact(); err == nil {
		t.Fatal("accepted unverified example")
	}
}

func TestSessionBinding(t *testing.T) {
	data := sample(t)
	x, key, err := NewChat(strings.NewReader(data), Options{}, Changes{})
	if err != nil {
		t.Fatal(err)
	}
	y, err := ResumeChat(strings.NewReader(data), Options{}, Changes{}, key)
	if err != nil || x.Mismatch != y.Mismatch || x.Control != y.Control {
		t.Fatal(err)
	}
	if _, err := ResumeChat(strings.NewReader(data+"\n"), Options{}, Changes{}, key); err == nil {
		t.Fatal("changed input")
	}
	key[len(key)-1] ^= 1
	if _, err := ResumeChat(strings.NewReader(data), Options{}, Changes{}, key); err == nil {
		t.Fatal("corrupt session")
	}
}
