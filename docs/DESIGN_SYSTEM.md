# Refline Design System

The user approved the orange identity and branch mark on December 20, 2026. The [December 28 redesign mockup](mockups/overview-board.html) and [approved spec](superpowers/specs/2026-12-28-ui-redesign-design.md) set the current direction for pages and forms. Screens follow the approved design where the API provides the data.

## Direction

Modern Developer + Minimal SaaS. The app should feel clean, premium, compact and practical for daily development. Use the reference layout with a distinct orange branch-shaped logo, neutral backgrounds, restrained borders, readable typography and clear primary actions.

## Brand

- Product name is Refline. Use lowercase `refline` for the wordmark.
- Logo combines a lowercase r-like stem and two Git branch nodes in orange.
- Use a light wordmark on dark surfaces and a dark wordmark on light surfaces.
- Create a standalone branch mark for the favicon and collapsed sidebar.
- Use the logo concept supplied by the user as the visual source.

## Semantic design tokens

The values below match the frontend theme tokens.

| Token | Light | Dark |
| --- | --- | --- |
| ground | #E4E6EC | #0D0F13 |
| canvas | #F7F8FA | #181B21 |
| surface | #FFFFFF | #21252D |
| raise | #FFFFFF | #2A2F39 |
| surface-muted | #EEF0F4 | #2B3039 |
| text | #18181B | #F4F4F5 |
| text-muted | #62666F | #A1A1AA |
| border | #E0E1E6 | #30353F |
| control-border | #8A8D95 | #7F8490 |
| accent | #FF6B35 | #FF6B1A |
| main-line | #E65520 | #FF6B1A |
| accent-foreground | #21140E | #21140E |
| accent-text | #AC350B | #FF9865 |
| focus | #2563EB | #93B4FF |
| todo | #5E6571 | #B2B5BE |
| in-progress | #1D60BC | #70B9FF |
| merged | #6F42C1 | #B89AF0 |
| done | #08754B | #62D99C |
| danger | #B42318 | #FF897E |
| warning | #8C5100 | #FFC269 |

Use dark foreground on orange primary controls. Use a contrast-safe accent-text tone for inline text. Status indicators combine visible text with icons or shapes. Thin decorative separators can use border tokens; essential control boundaries use control-border or another verified 3:1 treatment.

## Type, spacing and surfaces

| Element | Specification |
| --- | --- |
| UI font | Inter for Latin text, IBM Plex Sans Thai for Thai text, with system fallbacks |
| Branch and ID font | Geist Mono, system monospace fallback |
| Page title | 20–22px, semibold |
| Section title | 14–15px, semibold |
| Body | 14px, 15px on touch and narrow screens |
| Metadata | 11–13px, readable contrast |
| Control height | 32px, 28px in toolbars, 44px on touch and narrow screens |
| Page edge | Shell content inset is 28px vertically and 36px horizontally on desktop, 16px below 768px. Outside the shell, `--edge` is 20px on desktop and 16px on narrow screens |
| Heading to content | `--stack`: 16px |
| Between blocks and cards | `--gap`: 12px |
| Inside cards | `--inset`: 14px |
| List rows | `--row`: 8px above and below |
| Radius | 6–7px controls, 8–12px cards and dialogs |
| Icons | Own outline set in `frontend/src/components/icon.tsx`, 16px default |
| Motion | 150–200ms subtle state and dialog transitions |

Draw the 44px workspace grid behind the content with a low-contrast tint. Use `--lift` for panels on the canvas and `--float` for popovers and the raised task detail. Use borders between rows and between sections in Settings.

Use orange for the base line and status colours for the branch lines and nodes. A solid line shows confirmed GitHub state. A dashed line marks a planned or unconfirmed step. Circles mark status or a point where a branch leaves or returns to its base. Keep state available as text and use branch glyphs when there is no room for a time axis. The small branch glyphs draw their base line in `accent`, as in the mockup; larger drawings use `main-line`. Outline icons use a 1.8 stroke. A branch without commits is grey. It is blue from its first pushed commit until its pull request is merged, and the text tells whether a pull request is open.

## App shell and board

The desktop shell has a collapsible sidebar, workspace breadcrumb, topbar, board toolbar, four Kanban columns (To do, In progress, Merged, Completed) and a right detail panel. The sidebar contains Overview, My tasks, Project board, Branches, Members, Activity and Settings.

- The desktop sidebar is 204px wide or 56px as a rail. Keep its saved choice when opening another workspace page. At 1280px and above, show task details beside the board. Use the responsive detail dialog below that width, with an explicit full-view action.
- Reserve the accent for primary actions, the selected item and link arrows. Active navigation, toggles and filters use neutral surfaces.
- The workspace list opens with the last opened workspace, followed by invitations and all workspaces. The list offers search and a grid/list toggle.
- Group navigation into Workspace (Overview, My tasks, Project board, Activity) and Development (Branches, Members, Settings). Anchor the profile at the bottom of the sidebar. Manage repositories from Settings under Integrations.
- Show the repository select on task pages and Branches only. The topbar button switches between light and dark; Settings offers Light, Dark and System.
- Group My tasks into Overdue, Today, Upcoming, No due date and Completed. Show counts that cover only loaded pages with a plus sign.
- Do not show controls or figures that the API cannot back.
- Keep the topbar above both the board and the detail panel. Place repository context at the left and global search for tasks and their branches and theme controls at the right. Put Board/List/Archived, Filter and Sort above the four status columns. The board and its list start with the newest task first, and My Tasks starts with the due date. The Archived view has no Sort, because the task archived last comes first. My Tasks has List/Archived. An archived task offers Restore, and to an Owner or Admin also Delete in the outlined danger tone, which asks for confirmation.
- A card in Merged shows the CI state of the merge commit as text with an icon. Running CI has a spinner and no button. Every other state has a Move to Completed button, and running or failed CI asks for confirmation first.
- Place the task title and description above the properties, Branch, Changes and Archive. Keep the detail header and action row visible while the middle scrolls. Changes appears for a single eligible open branch when the branch list is complete.
- Keep selected task clearly outlined with the brand accent.
- Task cards show ID, title, task type, priority, branch state/name when relevant and assignees. Use a colored edge and readable text badge for classified tasks. Feature is green, Fix red, Hotfix orange, Refactor purple, Docs blue, Test yellow and Chore gray. Unclassified tasks use the neutral card surface.
- Use compact priority bars, assignee avatars, status counts and a per-column Add task action. Use the validated default branch naming format and show suggested versus confirmed branch state. Comment counts belong to a future comments feature outside MVP scope.
- A branch card that cannot be deleted because of a GitHub rule shows a Protected label with a lock, a disabled Delete branch button and the reason as text.
- When a branch rule of Refline refuses an action, its button is disabled and a text beside it names who is allowed.
- Settings > Branch rules is a table with one row per branch and Other branches last. Each right is a button that opens a dialog with a role list and people to tick. Changes stay a draft until Save changes. Below 1024px each row becomes a card with labelled values. A warning that the rules apply only in Refline is always visible, and no text calls a branch fully protected.
- A deleted branch card offers Restore branch as a secondary action. Without a known last commit it shows the reason as text and no button.
- Branch suggestions use an explicit pending or suggested label until creation is verified.
- The Git Branch section presents base selection, proposed name, optional simple branch diagram, regenerate and create actions.
- Board/List/Archived switch, filters and New task remain discoverable.
- Show the repository selector in task and branch views for legacy workspaces with multiple associations. Settings > Integrations shows the bound repository and its connection status, with reconnection when needed.
- An Activity event with a destination is one link over the whole row with an arrow at its end, on Activity and in Recent activity. An event without one, such as a deleted task, is plain text without an arrow. A link to an archived task opens the Archived view.
- Overview shows status counts, the Branch Map, Needs attention and Recent activity. The map keeps a merge for 14 days, also after its branch is deleted, and hides unmerged work that was deleted. Open only and the count of open branches leave out a branch whose task is Merged, Completed or archived, unless its pull request is open. A merged branch turns green with the text Completed when its task is Completed, unless its CI failed or still runs. Vertical lines stay 8px apart, so a line can sit slightly beside its exact date. Status counts and the map refresh every 30 seconds while the page is in use. The map flags incomplete lists and lets the user load more repository data. An aggregate CI result stays labeled as a task result when several branches could be its source. Branches opens to the groups Needs a check, Open, Merged and Deleted.

- Write every text in English and Thai. Dates use the Gregorian calendar in both languages.

## Popup input rules

| Action | Surface |
| --- | --- |
| Create/Edit Workspace | Centered dialog |
| Connect Repository | Searchable dialog |
| Invite/Edit Member | Dialog |
| Create/Edit Task | Dialog with labeled inputs |
| Settings | Dialog or focused form dialog |
| Review task | Desktop right detail panel, mobile detail surface |
| Generate/Edit/Create Branch | Dialog launched from detail surface |
| Destructive action | Alert dialog |
| Success/Failure | Toast and persistent inline error where needed |

Dialogs should have titles, focus management, Escape handling, background scroll locking, sensible width, visible labels, keyboard-accessible controls, inline validation and a pending state. Prevent duplicate submits. Closing with unsaved changes requires a friendly confirmation: use `useDiscardGuard` and `DiscardGuard` for Escape, the close button and Cancel. On mobile, use bottom sheets or full-screen dialogs depending on input length. Avoid nested modal stacks.

Forms follow the controls of the mockup. Task type is a row of coloured choices (`type-choices`), workspace role and merge method are lists with a description (`option-list`), and repository access is a segment (`segment-choices`). All three are native radio buttons. The branch form names the repository as text and shows a select only when the workspace has several. Links out and deletion sit at the left of the dialog actions.

Toasts appear at the bottom right, or across the bottom below 768px, and inside the open dialog when there is one. Show three at most. A success leaves after 4 seconds unless it is hovered or focused; an error stays until dismissed. Use an error toast only when no dialog or form can show the error inline.

A button that opens a destructive action uses the outlined danger tone (`secondary-button` with `data-tone="danger"`). The solid `danger-button` only confirms it, including a confirmation that takes access away from people. Signing out and archiving a task keep the normal tone. Failed and conflicting states use the danger tone.

Keep the user on the current context after success and update the board via cache invalidation. Offer retry for safe failures. Preserve unsaved inputs on validation and retryable failures.

## Responsive behavior

| Width | Design |
| --- | --- |
| 1280px and above | Sidebar + board, optional detail panel based on available width |
| 768–1279px | Collapsible navigation; detail as overlay when board would become cramped |
| 360–767px | Mobile navigation; status tabs or list-style board; full-width cards and detail/dialog surface |

On small screens, support 44px touch controls where practical. Keep long branch names wrappable or copyable. Provide ordinary status selection as an alternative to drag/drop. Preserve all actions at 200% text zoom and prevent unintended horizontal overflow.

## States and accessibility

- Theme preference supports Light, Dark and System with no avoidable flash.
- Keyboard order follows the visual reading order and dialogs restore focus.
- A link that opens another page shows `LinkPending`. After a section or workspace change, the focus returns to the section link or the page content, and `NavigationStatus` announces a slow load.
- Use semantic landmarks, labels and accessible names for icon buttons.
- Meet WCAG AA contrast targets (4.5:1 for normal text, 3:1 for large text and meaningful UI boundaries).
- Include loading, empty, offline/dependency failure, permissions error, conflict, pending and success states.
- Respect reduced-motion preferences and announce important async status changes.
- Test 360, 390 and 1280px with short and long task titles/branch names in both themes; include keyboard, 200% zoom and mobile emulation.

## Mockup deliverables

These were the deliverables of Phase 01. They are in `docs/mockups/`, and [`overview-board.html`](mockups/overview-board.html) is the current reference.

Create desktop board and task detail in Light and Dark modes, a mobile board/detail view, Create Task, Invite Member and Create Branch dialogs. Use representative sample data and the user-provided Refline logo concept. The board prototype uses initials for sample avatars until GitHub user images are available during implementation. Desktop previews use the supplied dark reference by default and also support Light and System.
