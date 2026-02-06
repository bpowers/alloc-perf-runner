package collect

import (
	"testing"
)

func TestParseTimeOutput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    *TimingResult
		wantErr bool
	}{
		{
			name:  "typical values",
			input: "1.23 12345 1.01 0.20 100 5000",
			want: &TimingResult{
				ElapsedNS:    1230000000,
				RSSB:         12345 * 1024,
				UserNS:       1010000000,
				SystemNS:     200000000,
				PageFaults:   100,
				PageReclaims: 5000,
			},
		},
		{
			name:  "zero values",
			input: "0.00 0 0.00 0.00 0 0",
			want: &TimingResult{
				ElapsedNS:    0,
				RSSB:         0,
				UserNS:       0,
				SystemNS:     0,
				PageFaults:   0,
				PageReclaims: 0,
			},
		},
		{
			name:  "large values",
			input: "123.456 999999 100.789 50.321 999 88888",
			want: &TimingResult{
				ElapsedNS:    123456000000,
				RSSB:         999999 * 1024,
				UserNS:       100789000000,
				SystemNS:     50321000000,
				PageFaults:   999,
				PageReclaims: 88888,
			},
		},
		{
			name:  "nanosecond precision rounding",
			input: "1.2345678905 0 0.00 0.00 0 0",
			want: &TimingResult{
				ElapsedNS:    1234567891,
				RSSB:         0,
				UserNS:       0,
				SystemNS:     0,
				PageFaults:   0,
				PageReclaims: 0,
			},
		},
		{
			name:  "sub-second elapsed",
			input: "0.05 2048 0.03 0.01 2 100",
			want: &TimingResult{
				ElapsedNS:    50000000,
				RSSB:         2048 * 1024,
				UserNS:       30000000,
				SystemNS:     10000000,
				PageFaults:   2,
				PageReclaims: 100,
			},
		},
		{
			name:    "too few fields",
			input:   "1.23 12345 1.01",
			wantErr: true,
		},
		{
			name:    "too many fields",
			input:   "1.23 12345 1.01 0.20 100 5000 extra",
			wantErr: true,
		},
		{
			name:    "non-numeric elapsed",
			input:   "abc 12345 1.01 0.20 100 5000",
			wantErr: true,
		},
		{
			name:    "non-numeric RSS",
			input:   "1.23 abc 1.01 0.20 100 5000",
			wantErr: true,
		},
		{
			name:    "non-numeric user",
			input:   "1.23 12345 abc 0.20 100 5000",
			wantErr: true,
		},
		{
			name:    "non-numeric system",
			input:   "1.23 12345 1.01 abc 100 5000",
			wantErr: true,
		},
		{
			name:    "non-numeric page faults",
			input:   "1.23 12345 1.01 0.20 abc 5000",
			wantErr: true,
		},
		{
			name:    "non-numeric page reclaims",
			input:   "1.23 12345 1.01 0.20 100 abc",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTimeOutput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseTimeOutput() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.ElapsedNS != tt.want.ElapsedNS {
				t.Errorf("ElapsedNS = %d, want %d", got.ElapsedNS, tt.want.ElapsedNS)
			}
			if got.RSSB != tt.want.RSSB {
				t.Errorf("RSSB = %d, want %d", got.RSSB, tt.want.RSSB)
			}
			if got.UserNS != tt.want.UserNS {
				t.Errorf("UserNS = %d, want %d", got.UserNS, tt.want.UserNS)
			}
			if got.SystemNS != tt.want.SystemNS {
				t.Errorf("SystemNS = %d, want %d", got.SystemNS, tt.want.SystemNS)
			}
			if got.PageFaults != tt.want.PageFaults {
				t.Errorf("PageFaults = %d, want %d", got.PageFaults, tt.want.PageFaults)
			}
			if got.PageReclaims != tt.want.PageReclaims {
				t.Errorf("PageReclaims = %d, want %d", got.PageReclaims, tt.want.PageReclaims)
			}
		})
	}
}
