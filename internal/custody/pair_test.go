package custody

import "testing"

func TestVolumeProof(t *testing.T) {
	on, off, partial := 1, 0, 2
	for _, tc := range []struct {
		name, bus string
		usb, ro   bool
		p, c      *int
		ok        bool
	}{
		{"USB", "USB", true, false, &on, &on, true},
		{"internal", "NVMe", false, false, &on, &on, true},
		{"wrong primary", "NVMe", true, false, &on, &on, false},
		{"wrong backup", "USB", false, false, &on, &on, false},
		{"readonly", "SATA", false, true, &on, &on, false},
		{"suspended", "NVMe", false, false, &off, &on, false},
		{"in progress", "NVMe", false, false, &on, &partial, false},
		{"unknown", "NVMe", false, false, nil, nil, false},
		{"unverified", "USB", true, false, &on, nil, false},
		{"virtual", "Virtual", false, false, &on, &on, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (volumeProof{Disk: "physical", Bus: tc.bus, ReadOnly: tc.ro, Protection: tc.p, Conversion: tc.c}).validate(tc.usb)
			if (err == nil) != tc.ok {
				t.Fatal(err)
			}
		})
	}
}
