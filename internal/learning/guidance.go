package learning

// QuestionGuidance changes the amount of scaffolding, never the clinical facts
// or release prerequisites. It uses the current question's difficulty, not the
// student's estimated level, and cannot copy keys or editorial explanations.
func QuestionGuidance(difficulty string) []string {
	switch difficulty {
	case "basic":
		return []string{
			"Identifica qué te pide la pregunta y localiza los datos disponibles que se relacionan con esa decisión.",
			"Compara cada alternativa con esos datos. No supongas resultados de pruebas ni información que todavía no se ha mostrado.",
		}
	case "intermediate":
		return []string{"Relaciona los datos disponibles con la decisión solicitada y compara las alternativas sin asumir información futura."}
	default:
		return []string{}
	}
}

// The learner receives only authorized text, without the editorial dependency
// graph. Future blocks never leave the backend before their prerequisites.
type publicContextBlock struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
