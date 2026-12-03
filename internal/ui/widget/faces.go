package widget

import "viewrab/internal/ui/text"

// Faces are the faces the cards and dialogs set their text in.
type Faces struct {
	// Text is the body text, Small the secondary lines, Bold the emphasised
	// ones, Title a card's title and Hero the big figure of a result.
	Text, Small, Bold, Title, Hero *text.Face
	// Mono sets codes, such as clause numbers.
	Mono *text.Face
}
