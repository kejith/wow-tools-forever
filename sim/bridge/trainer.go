package bridge

import (
	"errors"

	"github.com/kejith/wow-tools-forever/sim/internal/game"
	"github.com/kejith/wow-tools-forever/sim/internal/i18n"
	"github.com/kejith/wow-tools-forever/sim/internal/pyjson"
	"github.com/kejith/wow-tools-forever/sim/tools/trainer"
)

func init() { register("trainer", trainerCmd) }

// trainerCmd lists the spells the character could learn at the class trainer now.
func trainerCmd(a *Args) (*pyjson.Obj, error) {
	files := game.FindChars(a.Wow, a.Char)
	if len(files) == 0 {
		return nil, errors.New(i18n.T("No WoW Tools Forever export found for \"{char}\".", "char", a.Char))
	}
	c, err := loadChar(files[0])
	if err != nil {
		return nil, err
	}
	return trainer.Compute(c, "")
}
