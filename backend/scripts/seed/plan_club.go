package main

import (
	"fmt"
	"image"
	"image/color"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
)

// The duckwalking club: a made-up sports club ("Watschelbande e.V.") with a board, coaches, a junior
// squad, adult members, volunteers, and a few people whose access ends. Names are invented. Folders
// are staff/office, staff/coaches, members/juniors, members/adults and volunteers.

var clubPeople = []person{
	{"staff/office", "lena", "Lena Fischer", ""},
	{"staff/office", "tobias", "Tobias Brandt", ""},
	{"staff/office", "mira", "Mira Kaya", ""},
	{"staff/coaches", "jonas", "Jonas Lehmann", ""},
	{"staff/coaches", "svenja", "Svenja Krüger", ""},
	{"staff/coaches", "piet", "Piet Albers", ""},
	{"staff/coaches", "amara", "Amara Okonkwo", ""},
	{"members/juniors", "finn", "Finn Haas", ""},
	{"members/juniors", "ida", "Ida Voigt", ""},
	{"members/juniors", "leo", "Leo Berger", ""},
	{"members/juniors", "emma", "Emma Sommer", ""},
	{"members/adults", "anna", "Anna Keller", ""},
	{"members/adults", "markus", "Markus Weber", ""},
	{"members/adults", "sophie", "Sophie Neumann", ""},
	{"members/adults", "khaled", "Khaled Nasser", ""},
	{"members/adults", "julia", "Julia Hartmann", ""},
	{"members/adults", "dennis", "Dennis Wolf", "2027-03-31"}, // a trial membership
	{"volunteers", "rike", "Rike Dommer", ""},
	{"volunteers", "gerd", "Gerd Pohl", ""},
}

// clubIn is everyone of the club in folder, as memberships without expiry.
func clubIn(folder string) []membership {
	var out []membership
	for _, p := range clubPeople {
		if p.folder == folder {
			out = append(out, membership{username: p.username})
		}
	}
	return out
}

var clubGroups = []group{
	{"committee", "staff/office", "The board of the club", []membership{
		{"lena", "", "chair"}, {"tobias", "", "treasurer"}, {"jonas", "", "head coach"},
	}},
	{"trainers", "staff/coaches", "Everyone who coaches a session", clubIn("staff/coaches")},
	{"juniors-squad", "members/juniors", "Under-14 training group", clubIn("members/juniors")},
	{"adult-members", "members/adults", "Everyone with an adult membership", clubIn("members/adults")},
	{"race-team", "members/adults", "Entered for the spring duck race", []membership{
		{"markus", "2027-05-31", "spring season"}, {"sophie", "2027-05-31", "spring season"}, {"khaled", "2027-05-31", "spring season"},
	}},
	{"newsletter", "volunteers", "Writes and sends the monthly newsletter", []membership{
		{"gerd", "", "editor"}, {"rike", "", ""}, {"mira", "", "sends it"},
	}},
	{"hall-keys", "staff/office", "Keys to the sports hall", []membership{
		{"tobias", "", ""}, {"jonas", "", ""}, {"piet", "", ""}, {"amara", "", ""},
	}},
}

var clubGrants = []grant{
	{ref{"group", "committee"}, access.Read, ref{"folder", "staff"}, true},
	{ref{"group", "committee"}, access.Write, ref{"folder", "members"}, true},
	{ref{"group", "committee"}, access.Credentials, ref{"folder", "staff/office"}, true},
	{ref{"group", "trainers"}, access.Read, ref{"folder", "members/juniors"}, true},
	{ref{"group", "trainers"}, access.Read, ref{"folder", "members/adults"}, true},
	{ref{"user", "mira"}, access.Write, ref{"folder", "members"}, true},
	{ref{"user", "jonas"}, access.Members, ref{"group", "juniors-squad"}, false},
	{ref{"user", "lena"}, access.Read, ref{"folder", ""}, true},
	{ref{"group", "newsletter"}, access.Read, ref{"folder", "members/adults"}, true},
}

var clubClients = []client{
	{"wiki", "Trainer handbook", []ref{{"group", "trainers"}, {"group", "committee"}}},
	{"crm", "Membership desk", []ref{{"group", "committee"}, {"folder", "staff/office"}}},
}

var clubThemes = []theme{
	{"", "Watschelbande", "#e0a100", func() image.Image { return drawLogo(color.RGBA{224, 161, 0, 255}, 2) }, nil},
}

var clubPlan = plan{people: clubPeople, groups: clubGroups, grants: clubGrants, clients: clubClients, themes: clubThemes}

// planNamed is the dataset named by SEED_PLAN: "" or "acme" for the ACME plan the tests rely on, or
// "duckwalking" for the sports club.
func planNamed(name string) (plan, error) {
	switch name {
	case "", "acme":
		return acmePlan, nil
	case "duckwalking":
		return clubPlan, nil
	}
	return plan{}, fmt.Errorf("SEED_PLAN %q: want acme or duckwalking", name)
}
