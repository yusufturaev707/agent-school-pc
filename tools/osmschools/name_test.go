package main

import "testing"

func TestSchoolName(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"Uychi tumani 1-maktab", "1-son maktab", true},
		{"Uchqo'rg'on tumani 11-maktab", "11-son maktab", true},
		{"Paxtaobod tumani 69-IDUM", "69-son IDUM", true},
		{"Namangan shahar 6-DIUM", "6-son DIUM", true},
		{"Shkola No. 18", "18-son maktab", true},
		{"Shkola No.  16", "16-son maktab", true},
		{"Sredniaia shkola No. 8", "8-son maktab", true},
		{"School #2", "2-son maktab", true},
		{"school number #12", "12-son maktab", true},
		{"School \uFFFD239", "239-son maktab", true},
		{"Secondary school of Chimbay district №5", "5-son maktab", true},
		{"23-mektep", "23-son maktab", true},
		{"13", "13-son maktab", true},
		{"1-umum ta'lim maktabi", "1-son maktab", true},
		{"12-sonli umumiy o'rta ta'lim maktabi", "12-son maktab", true},
		{"5-son maktab-internat", "5-son maktab-internat", true},
		{"Xiva shahridagi prezident maktabi", "Xiva shahridagi prezident maktabi", true},
		{"Xo\uFFFDjaobod tuman ixtisoslashtirilgan maktabi", "Xo'jaobod tuman ixtisoslashtirilgan maktabi", true},

		{"Zomin tumani 13-maktab Tam-Tum filiali", "13-son maktab (Tam-Tum filiali)", true},
		{"Baxmal tumani 62-maktab filiali", "62-son maktab filiali", true},
		{"Baxmal tumani 48-maktab O'ray filiali", "48-son maktab (O'ray filiali)", true},

		{"Paxtaobod tumani 37-Ixtisoslashtirilgan maktab", "37-son ixtisoslashtirilgan maktab", true},
		{"8 son ixtisoslashgan maktaba", "8-son ixtisoslashtirilgan maktab", true},
		{"Oqqo'rg'on tumani 78-sonli Ixtisoslashtirilgan maktab internati", "78-son ixtisoslashtirilgan maktab-internat", true},
		{"Andijon shahar 26-sonli ixtisoslashgan maxsus maktab", "26-son ixtisoslashtirilgan maktab", true},

		{"60-o'rta maktab", "60-son maktab", true},
		{"20 O'rta maktab", "20-son maktab", true},
		{"10-sonliy umumiy o'rta ta'lim maktabi", "10-son maktab", true},

		{"Umumta'lim maktabi", "", false},
		{"Oxbridge International School", "", false},
		{"Chastnaia shkola: Virtus international school", "", false},
		{"Maktab", "", false},
		{"maktab", "", false},
		{"", "", false},
		{"Music School Number 5", "", false},
		{"3-son bolalar musiqa va san'at maktabi", "", false},
		{"Sport maktabi", "", false},
		{"Genius English Courses", "", false},
		{"ALFA SCHOOL learning center", "", false},
		{"Akadem. Litsei No. 1", "", false},
		{"Nukus Specialized Boarding School of the Olympic Reserve", "", false},
		{"Thompson School", "", false},
	}
	for _, c := range cases {
		got, ok := schoolName(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("schoolName(%q) = %q, %v; kutilgan %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestByName(t *testing.T) {
	mk := func(name string, x, y float64) *district {
		return &district{name: name, minX: x - 0.2, maxX: x + 0.2, minY: y - 0.2, maxY: y + 0.2}
	}
	baxmal := mk("Baxmal tumani", 67.9, 39.6)
	nt := mk("Namangan tumani", 71.7, 41.0)
	ns := mk("Namangan shahri", 71.67, 40.99)
	bostonA := mk("Bo'ston tumani", 72.0, 40.7) // Andijon
	bostonQ := mk("Bo'ston tumani", 60.9, 41.9) // Qoraqalpog'iston (Ellikqal'a)
	idx := buildNameIndex([]*district{baxmal, nt, ns, bostonA, bostonQ})
	cases := []struct {
		raw  string
		x, y float64
		want *district
	}{
		{"Baxmal tumani 31-maktab", 67.8, 39.75, baxmal},
		{"Namangan shahar 51-maktab", 71.67, 40.99, ns},
		{"Namangan tumani 3-maktab", 71.67, 40.99, nt},
		{"Bo'ston tumani 7-maktab", 72.05, 40.7, bostonA},
		{"Bo'ston tumani 7-maktab", 60.95, 41.9, bostonQ},
		{"Baxmal tumani 31-maktab", 71.0, 41.0, nil}, // nom boshqa joyni aytyapti — ishonilmaydi
		{"31-maktab", 67.9, 39.6, nil},
	}
	for _, c := range cases {
		if got := idx.byName(c.raw, c.x, c.y); got != c.want {
			t.Errorf("byName(%q) = %v; kutilgan %v", c.raw, got, c.want)
		}
	}
}
