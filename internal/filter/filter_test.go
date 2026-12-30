package filter

import "testing"

func TestMatch(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"junior go developer", "Junior Go developer, Минск, remote", true},
		{"golang trainee", "Golang Trainee program", true},
		{"stazher go-razrabotchik", "Стажёр Go-разработчик", true},
		{"go dev with intern in parentheses", "Go-разработчик (стажёр)", true},
		{"trainee backend go", "Trainee Backend (Go)", true},
		{"dzhun na go", "Ищем джуна на Go", true},
		{"golang intern", "Golang Intern", true},
		{"internship go", "Стажировка Go", true},
		{"senior golang", "Senior Golang developer", false},
		{"junior python", "Junior Python developer", false},
		{"junior java", "Junior Java developer, 2 years ago", false},
		{"internet is not intern", "Интернет-магазин ищет Go разработчика", false},
		{"verb go", "Junior frontend, let's go to market", false},
		{"jungle is not junior", "Джунгли Go", false},
		{"junior devops", "Junior DevOps Engineer", true},
		{"devops stazher", "Стажёр DevOps-инженер, Минск", true},
		{"devops dzhun", "Ищем джуна на позицию девопс", true},
		{"trainee sre", "SRE Trainee", true},
		{"senior devops", "Senior DevOps", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Match(tt.text); got != tt.want {
				t.Errorf("Match(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}
