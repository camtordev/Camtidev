package explore

import (
	"regexp"
	"slices"
)

// The libraries of components write their buttons as type="button" and send the form with a script, as Material UI with
// Formik does. For the browser such a form has no submit button, and its login looked like none (PhoneCareHub).

// notSender matches the names of the buttons of a form that do something else than to send it.
var notSender = regexp.MustCompile(`(?i)^(?:cancel|close|clear|reset|back|previous|prev|show|hide|toggle|add|remove|` +
	`browse|upload|choose|select|cancelar|cerrar|limpiar|volver|atr[aá]s|anterior|mostrar|ocultar|` +
	`agregar|a[nñ]adir|quitar|subir|elegir|seleccionar)\b`)

// MarkScripted marks, in each form without a submit button, the last button that may send it. Of the controls outside
// any form, only a password with a button that names a login or a sign-up counts.
func MarkScripted(elements []Element) {
	last := map[string]int{}
	for i, e := range elements {
		if e.maySend() {
			last[e.Form] = i
		}
	}
	for form, i := range last {
		sent := slices.ContainsFunc(elements, func(e Element) bool { return e.Form == form && e.isSubmit() })
		filled := slices.ContainsFunc(elements, func(e Element) bool {
			return e.Form == form && !e.Hidden && e.isControl() && (form != "" || e.isPassword())
		})
		elements[i].Scripted = filled && !sent
	}
}

// maySend reports whether a button that the browser does not take for a submit one may send its form.
func (e Element) maySend() bool {
	if e.Tag != "button" || e.Type != "button" || e.Role != "button" || e.Name == "" || e.Popup != "" || e.Hidden {
		return false
	}
	if e.isLoose() {
		return loginWords.MatchString(e.Name) || signUpWords.MatchString(e.Name)
	}
	return !notSender.MatchString(e.Name)
}
