package httpapi

// This file says why the LLM gave nothing, as far as it helps the marketer.

import (
	"errors"

	"campaign-composer/internal/llm"
)

const unusable = " Claude bu brief'e kullanılabilir bir yanıt vermedi. Yeniden deneyin; olmazsa brief'i değiştirip yeni bir kampanya oluşturun."

// callFailures follow "Segment hazırlanamadı." and "İçerik hazırlanamadı.". The
// error itself is only logged.
var callFailures = map[llm.ErrorKind]string{
	llm.Busy: " Claude şu anda yanıt vermiyor. Biraz sonra yeniden deneyin.",
	llm.Access: " Claude'a erişilemiyor: anahtarda, kredide ya da model ayarında bir sorun var." +
		" Yeniden denemek bunu çözmez; sistemi yöneten kişiye haber verin.",
	llm.Refused: unusable,
	llm.Broken:  unusable,
}

// failureKind is the kind of a failed call, or empty if err is something else.
func failureKind(err error) llm.ErrorKind {
	var failed *llm.CallError
	if errors.As(err, &failed) {
		return failed.Kind
	}
	return ""
}
