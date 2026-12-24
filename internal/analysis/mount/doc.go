// Package mount finds, without an LLM, the prefix under which a web framework mounts the routes of a file that is
// declared in another file or on its class: Django include(), Flask blueprints, Express app.use() and the
// @RequestMapping of a Spring controller. The extractors read one file
// at a time, so a route such as @bp.route('/login') loses the '/auth' that the app factory gives to its blueprint;
// the analysis stage rewrites those route facts with the Table this package builds (HU-ANA-04, CA-ANA-04.1).
package mount
