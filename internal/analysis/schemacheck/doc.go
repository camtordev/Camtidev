// Package schemacheck reads the rules of the forms that an application of JavaScript declares with a library of schemas
// (yup, zod or Joi), and which pages use each schema, by following their imports. It is how most applications of React
// check a form, and nothing of it is in the page until somebody breaks a rule (HU-ANA-03, HU-ANA-04).
package schemacheck
