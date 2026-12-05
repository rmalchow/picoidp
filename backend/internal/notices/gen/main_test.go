package main

import "testing"

// Short fixtures carrying each licence's operative phrase, as the classifier reads it.
func TestClassify(t *testing.T) {
	const (
		mit    = "Permission is hereby granted, free of charge, to any person obtaining a copy of this software"
		bsd2   = "Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:"
		bsd3   = bsd2 + " Neither the name of the copyright holder nor the names of its contributors may be used to endorse"
		apache = "Apache License\n   Version 2.0, January 2004\n http://www.apache.org/licenses/"
		mpl    = "Mozilla Public License Version 2.0\n==================================\n 1.12. " + mplSecondary
		isc    = "Permission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted, provided that the above\ncopyright notice and this permission notice appear in all copies."
		zbsd   = "Permission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted.\n\nTHE SOFTWARE IS PROVIDED \"AS IS\""
	)
	for _, c := range []struct{ name, text, want string }{
		{"MIT", mit, "MIT"},
		{"BSD-2-Clause", bsd2, "BSD-2-Clause"},
		{"BSD-3-Clause", bsd3, "BSD-3-Clause"},
		{"Apache-2.0", apache, "Apache-2.0"},
		{"MPL-2.0, naming the GNU licences as secondary", mpl, "MPL-2.0"},
		{"ISC", isc, "ISC"},
		{"MIT and Apache-2.0", mit + "\n\n" + apache, "MIT AND Apache-2.0"},
	} {
		got, err := classify(c.text)
		if err != nil || got != c.want {
			t.Errorf("%s: classify = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for _, c := range []struct{ name, text string }{
		{"0BSD", zbsd},
		{"MIT or GPL", "This software is dual-licensed under the MIT licence or the GNU General Public License.\n\n" + mit},
		{"unknown", "All rights reserved."},
	} {
		if got, err := classify(c.text); err == nil {
			t.Errorf("%s: classify = %q, want refused", c.name, got)
		}
	}
}
