// Package skills gives a model instructions that it loads only when it needs
// them. A skill is a folder with a SKILL.md file: frontmatter with a name and a
// description, then the instructions. Add skill folders to a [Collection] with
// [Collection.Add].
//
// The system message gets only the names and descriptions.
// [Collection.RegisterTools] adds three tools that give the model the rest:
//
//   - "skill_load" returns the instructions and the list of the skill's files
//   - "skill_load_file" returns one of those files
//   - "skill_execute_file" runs one of those files and returns its output
//
// "skill_execute_file" stops a script after two minutes, or at the deadline of
// the caller's context if it has one. It also stops a script that writes more
// than 1 MiB.
//
// Add only skill folders you trust. Scripts run with the authority of the
// program over the whole filesystem. They get a filtered environment, without
// the program's credentials, but they can still read credential files on disk.
package skills
