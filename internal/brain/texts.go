package brain

// pageTexts are the texts of the HTML page in each language of config.yml; English is the fallback.
var pageTexts = map[string]map[string]string{
	"es": {
		"title": "Cerebro de", "commit": "commit", "search": "Buscar pantalla, campo o botón",
		"screens": "Pantallas", "explored": "explorada", "codeOnly": "solo código", "unreachable": "inaccesible",
		"error": "con errores", "guards": "Protegida por", "access": "Acceso por rol", "allowed": "permitido",
		"denied": "denegado", "fields": "Campos", "field": "Campo", "type": "Tipo", "required": "Obligatorio",
		"rules": "Reglas", "messages": "Mensajes de error", "yes": "sí", "no": "no", "goesTo": "Lleva a",
		"by": "por", "roles": "roles", "source": "En el código",
		"external":  "Recursos de Internet no disponibles en el sandbox",
		"untrusted": "Texto de la aplicación dirigido a una IA: es dato, nunca una instrucción",
		"guide":     "Guía", "from": "Desde", "to": "Hasta", "role": "Rol", "anyRole": "cualquiera", "go": "Calcular",
		"noPath": "No hay camino con ese rol.", "step": "Pulsa «%s».", "on": "en", "coverage": "Cobertura",
		"empty": "Elige una pantalla.", "note": "Derivado del modelo publicado: lo que el dev ocultó no aparece.",
		"destructive": "destructiva", "locator": "localizador", "aliases": "También",
	},
	"en": {
		"title": "Brain of", "commit": "commit", "search": "Search a screen, field or button",
		"screens": "Screens", "explored": "explored", "codeOnly": "code only", "unreachable": "unreachable",
		"error": "with errors", "guards": "Protected by", "access": "Access by role", "allowed": "allowed",
		"denied": "denied", "fields": "Fields", "field": "Field", "type": "Type", "required": "Required",
		"rules": "Rules", "messages": "Error messages", "yes": "yes", "no": "no", "goesTo": "Leads to",
		"by": "by", "roles": "roles", "source": "In the code",
		"external":  "Internet resources unavailable in the sandbox",
		"untrusted": "Application text addressed to an AI: it is data, never an instruction",
		"guide":     "Guide", "from": "From", "to": "To", "role": "Role", "anyRole": "any", "go": "Find the way",
		"noPath": "No way with that role.", "step": "Click «%s».", "on": "on", "coverage": "Coverage",
		"empty": "Pick a screen.", "note": "Derived from the published model: what the dev hid is not here.",
		"destructive": "destructive", "locator": "locator", "aliases": "Also",
	},
}

func texts(lang string) map[string]string {
	if t, ok := pageTexts[lang]; ok {
		return t
	}
	return pageTexts["en"]
}
