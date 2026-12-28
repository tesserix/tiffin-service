package menu

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

var ErrRecipeConflict = errors.New("another owner changed this recipe. Copy your changes and reload before editing again")

type RecipeInput struct {
	Servings    int    `json:"servings"`
	Ingredients string `json:"ingredients"`
	Steps       string `json:"steps"`
	Notes       string `json:"notes"`
	Revision    int64  `json:"revision"`
}

type Recipe struct {
	ItemID string `json:"item_id"`
	Name   string `json:"name"`
	RecipeInput
}

func (s *Service) Recipes(ctx context.Context) ([]Recipe, error) {
	rows, err := s.store.pool.Query(ctx, `select i.id::text, i.name, coalesce(r.servings,0),
		coalesce(r.ingredients,''), coalesce(r.steps,''), coalesce(r.notes,''), coalesce(r.revision,0)
		from items i left join item_recipes r on r.item_id=i.id
		where i.archived_at is null order by i.name, i.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Recipe, error) {
		var r Recipe
		err := row.Scan(&r.ItemID, &r.Name, &r.Servings, &r.Ingredients, &r.Steps, &r.Notes, &r.Revision)
		return r, err
	})
}

func (s *Service) SaveRecipe(ctx context.Context, id, actor string, in RecipeInput) error {
	in.Ingredients = strings.TrimSpace(in.Ingredients)
	in.Steps = strings.TrimSpace(in.Steps)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Servings < 1 || in.Servings > 10000 || in.Ingredients == "" || in.Steps == "" ||
		utf8.RuneCountInString(in.Ingredients) > 8000 || utf8.RuneCountInString(in.Steps) > 16000 ||
		utf8.RuneCountInString(in.Notes) > 4000 || strings.ContainsRune(in.Ingredients+in.Steps+in.Notes, 0) {
		return fmt.Errorf("%w: check servings, ingredients and method", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.store.pool, func(tx pgx.Tx) error {
		if err := lockItem(ctx, tx, id); err != nil {
			return err
		}
		var revision int64
		if err := tx.QueryRow(ctx, `select coalesce((select revision from item_recipes where item_id=$1::uuid),0)`, id).Scan(&revision); err != nil {
			return err
		}
		if revision != in.Revision {
			return ErrRecipeConflict
		}
		_, err := tx.Exec(ctx, `insert into item_recipes(item_id,servings,ingredients,steps,notes,updated_by)
			values ($1,$2,$3,$4,$5,$6) on conflict(item_id) do update set
			servings=excluded.servings, ingredients=excluded.ingredients, steps=excluded.steps,
			notes=excluded.notes, updated_by=excluded.updated_by, updated_at=now(), revision=item_recipes.revision+1`,
			id, in.Servings, in.Ingredients, in.Steps, in.Notes, actor)
		return err
	})
}
