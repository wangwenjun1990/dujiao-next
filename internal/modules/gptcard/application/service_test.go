package application

import "testing"

func TestNormalizeExpiry(t *testing.T) {
	tests := []struct {
		name, month, year, wantMonth, wantYear string
	}{
		{name: "single digit month and two digit year", month: "1", year: "30", wantMonth: "01", wantYear: "2030"},
		{name: "already normalized", month: "12", year: "2030", wantMonth: "12", wantYear: "2030"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			month, year, err := normalizeExpiry(tt.month, tt.year)
			if err != nil {
				t.Fatalf("normalizeExpiry failed: %v", err)
			}
			if month != tt.wantMonth || year != tt.wantYear {
				t.Fatalf("got %s/%s, want %s/%s", month, year, tt.wantMonth, tt.wantYear)
			}
		})
	}
}

func TestNormalizeExpiryRejectsInvalidValues(t *testing.T) {
	for _, tt := range [][2]string{{"0", "2030"}, {"13", "2030"}, {"01", "2"}, {"01", "203"}, {"01", "abcd"}} {
		if _, _, err := normalizeExpiry(tt[0], tt[1]); err == nil {
			t.Fatalf("normalizeExpiry(%q, %q) succeeded", tt[0], tt[1])
		}
	}
}
