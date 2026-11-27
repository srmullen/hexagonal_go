# Tasks

The example domain shipped with the template: a minimal piece of work with a lifecycle. It exists to show domain rules living in the domain, and is designed to be deleted.

## Language

**Task**:
A single piece of work someone intends to do, identified independently of its title.
_Avoid_: Todo, item, ticket

**Title**:
The short, non-empty human-readable name of a Task.
_Avoid_: Name, label, summary

**Status**:
Where a Task sits in its lifecycle: exactly one of Open, Completed, or Archived.
_Avoid_: State, stage

**Open**:
The Status of a Task that still needs doing.
_Avoid_: Pending, active, new

**Completed**:
The Status of a Task whose work is done.
_Avoid_: Done, finished, closed

**Archived**:
The terminal Status of a Task that is retired; an Archived Task can never change again, including its Title.
_Avoid_: Deleted, hidden

## Actions

**Complete**:
Move an Open Task to Completed.
_Avoid_: Finish, close, done

**Reopen**:
Move a Completed Task back to Open.
_Avoid_: Undo, uncomplete

**Archive**:
Move an Open or Completed Task to Archived; the only way a Task leaves circulation, as Tasks are never deleted.
_Avoid_: Delete, remove, hide

**Rename**:
Change the Title of an Open or Completed Task.
_Avoid_: Edit, update
