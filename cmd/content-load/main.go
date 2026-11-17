// Local, explicit load of a prepared demonstration bank. Never run on production.
package main

import (
	"context"
	"flag"
	"fmt"
	"odyss/internal/content"
	"odyss/internal/platform"
	"odyss/migrations"
	"os"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	path := flag.String("file", "data/clinical/prepared-bank.json", "banco preparado auditable")
	apply := flag.Bool("apply", false, "aplicar a PostgreSQL local; sin esta opción solo valida")
	discipline := flag.String("discipline", content.DisciplineID, "disciplina existente")
	flag.Parse()
	f, err := os.Open(*path)
	if err != nil {
		return err
	}
	defer f.Close()
	bank, err := content.ReadPrepared(f)
	if err != nil {
		return err
	}
	questions := 0
	for _, c := range bank.Cases {
		questions += len(c.Questions)
	}
	fmt.Printf("Validación técnica: %d casos, %d preguntas. Revisión clínica: pendiente.\n", len(bank.Cases), questions)
	if !*apply {
		return nil
	}
	if err = platform.CheckLocal(); err != nil {
		return err
	}
	ctx := context.Background()
	db, err := platform.OpenDB(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = migrations.Apply(ctx, db, "content"); err != nil {
		return err
	}
	store := content.Store{DB: db}
	if err = store.Seed(ctx); err != nil {
		return err
	}
	updated := 0
	for _, c := range bank.Cases {
		changed, e := store.ApplyPrepared(ctx, c, *discipline)
		if e != nil {
			return e
		}
		if changed {
			updated++
		}
	}
	fmt.Printf("Aplicados: %d; sin cambios: %d. Historial preservado.\n", updated, len(bank.Cases)-updated)
	return nil
}
