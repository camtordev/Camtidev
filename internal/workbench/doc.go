// Package workbench has the tools with which a language model looks at a project before it proposes something: it reads
// its files, lists its folders and searches its code, always in the copy of the run and never outside it. What it
// returns goes to the model as data, without secrets and with a limit of size.
package workbench
