// Package debian finds which system packages an image lacks. It looks at the image itself, with the dynamic linker,
// for every library that a program needs and does not find, and asks the index of files of Debian, which says for each
// file the package that has it. No list of libraries is kept by hand.
package debian
