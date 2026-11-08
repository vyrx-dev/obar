# Project Obar: Architecture, Research & Implementation Pipeline

I want you to create a phased prompt pipeline for building a lightweight, performant status bar inspired by these two projects:

- **Tide Island:** https://github.com/enhaoswen/Tide-island.git
- **Noctalia:** https://github.com/noctalia-dev/noctalia

The goal is to combine the visual appeal and interactive experience of Tide Island with the performance, flexibility, and maintainability of a much lighter implementation.

## 1. Design direction and references

I really like Tide Island's visual design, animations, and interactive module menus, but I don't like its heavy QML implementation.

My priorities are:

- Better performance.
- Lower memory and CPU usage.
- Less dependency overhead.
- More room for future improvements.

I want to avoid the heavyweight QML component system, JavaScript runtime, and Qt dependency stack.

However, I don't want to sacrifice visual quality, animations, or usability just to achieve better performance.

The goal is to get the best of both worlds.

### Bar layout

I want a full-width, edge-to-edge bar, not a pill-shaped design like Tide Island.

I've shared an image of my current Waybar setup in the local project directory. **Use that image as the exact visual reference.** I want to replicate its appearance and layout as closely as possible, not redesign it or take creative liberties.

**Left side:**

- Workspace indicators matching my current Waybar appearance exactly.

**Middle:**

- An MPRIS media widget that detects media from MPD clients, browsers, and other supported players.
- Check Noctalia's media implementation for reference.

**Right side, in this exact order:**

1. Nix update module. Check my existing script at `/etc/nixos/modules/home-manager/files/scripts/last-updated-nix` to understand how I track the last Nix update.
2. CPU usage, without temperature. The module itself should change colour when usage reaches critical levels, such as turning red.
3. RAM usage.
4. Disk usage, displayed as a percentage.
5. Wi-Fi status, including the connected network name.
6. Volume controls.
7. Battery module. On clicking it, show power profile options using `powerprofilesctl`. Check Noctalia for reference.
8. Clock.
9. System tray icons.

### Module interactions

I really like Tide Island's interactive module menus. For example, when clicking Wi-Fi, I want a menu with a similar appearance and feel. The same applies to other interactive modules.

However, these projects are references, not templates to copy entirely. I only want relevant ideas and implementations that actually benefit Obar.

Don't blindly replicate every feature or module from either project.

Tide Island uses QML, so investigate its interaction design and recreate the relevant parts using our chosen technology later.

## 2. Technology stack selection (high priority)

I'm not completely sure about the technology stack yet. I want you to research and compare the best options before committing to an implementation.

Noctalia uses a C++-based stack, but I'm also considering Go. I want to understand whether Go can deliver comparable or even better performance, lower resource usage, and a good development experience for this type of project.

Don't assume C++ is the best choice just because Noctalia uses it, or Go is the best choice because I prefer it.

Investigate and compare:

- C++ with Noctalia's existing stack.
- Go with suitable native UI and Wayland layer-shell libraries.
- i don't want to go to the rust path

Evaluate the complete technology stack, not just the programming languages.

Compare them based on:

- Runtime memory usage and CPU overhead.
- Startup time and idle resource consumption.
- Animation smoothness and rendering performance.
- Wayland layer-shell support and popup positioning.
- Interactive menus, transitions, and styling flexibility.
- System integration for audio, network, Bluetooth, battery, MPRIS, and tray icons.
- Dependency footprint and runtime requirements.
- Build complexity and cross-distro compatibility.
- Maintainability and development experience.
- Suitability for an open-source project that other developers can contribute to.

I'm particularly interested in whether Go is a practical choice for a native Wayland bar, since not every GUI toolkit or library supports creating a proper layer-shell bar in Go. and it's not piplar so it might be my selling point sticking out of the crowd but if it is Overengineering then rethought about it i don't want to burn tokens unnecessary

Don't recommend a stack based on theoretical benchmarks alone. Consider actual library maturity, available APIs, ecosystem limitations, and the amount of custom code required.

Provide a clear comparison with trade-offs and recommend the best overall stack for Obar.

**Do this research before choosing the architecture or starting implementation.** I want a reasoned decision, not an arbitrary technology choice.

## 3. Project structure and code quality

The project name is **obar**.

Both Tide Island and Noctalia repositories have already been cloned locally in the same directory where the agent will run. Their directory names are available in the project directory.

Do not waste tokens checking their repositories online. Inspect the local clones and use their actual implementations as references.

I want the codebase to be:

- Lightweight and performance-focused.
- Properly structured without unnecessary abstractions.
- Easy for developers to understand, maintain, and contribute to.
- Human-friendly rather than looking AI-generated or vibe-coded.
- Agent-friendly, so future agents can understand the architecture without me having to explain everything.
- Written with descriptive, self-explanatory variable and function names.

Don't blindly follow idiomatic patterns if a simpler and more maintainable approach works better.

I intend to publish this project, so code quality, readability, and maintainability matter.

Avoid:

- Unnecessary abstractions and excessive modularization.
- Overengineering simple functionality.
- Copying large portions of reference projects that we won't actually use.
- Adding features just because they exist in Noctalia or Tide Island.
- Excessive comments that explain obvious code.

Only add comments where they genuinely help explain something that might be unclear to another developer or to me in the future.

## 4. Phased implementation strategy

Don't try to build everything at once.

Start by researching the existing codebases, suitable technologies, libraries, tools, and project structure. Then create a practical phased implementation pipeline.

The first priority is to replicate my existing Waybar appearance as closely as possible.

Once the basic bar is working, implement and test features incrementally.

Suggested order:

1. Workspace indicators.
2. Clock.
3. Battery module.
4. Volume module, including right-click to mute.
5. Nix update module.
6. CPU, RAM, and disk modules.
7. Wi-Fi module.
8. MPRIS media widget.
9. System tray.
10. More advanced Tide Island-style interactive menus and animations.

You can adjust the order if there's a good technical reason, but don't jump ahead or implement features I haven't asked for.

Build each module independently where practical, verify it works, and then move to the next one.

The interactive menus should be introduced progressively rather than attempting to recreate all of Tide Island's functionality immediately.

## 5. Agent workflow and context management

I'm using DeepSeek V4.1 Flash through OpenCode as my local coding agent.

I want you to create a practical workflow using specialized subagents where appropriate.

For example:

- Research agent for investigating reference implementations, libraries, and architecture.
- Architecture agent for reviewing the proposed structure and technical decisions.
- Implementation agents for specific modules or features.
- Review/testing agent for checking code quality, correctness, and performance.

Always make appropriate use of subagents to distribute research and implementation tasks and manage the main context window efficiently.

However, don't create unnecessary agents or complicated orchestration. Keep the workflow optimized and practical.

Use an effective prompting and agent workflow suitable for 2026. Avoid excessive planning, redundant research, or unnecessary tool calls that waste tokens.

## 6. Project tracking and documentation

Maintain project context files such as:

- `PROGRESS.md` - completed work, current implementation status, and important decisions.
- `TODO.md` - pending tasks and upcoming implementation phases.
- `AGENTS.md` - project architecture, conventions, development instructions, and information future agents need.

You can organize these differently if there's a simpler approach, but the important thing is that project knowledge is preserved.

Keep these files updated after every meaningful phase so future agents can continue working without requiring me to explain the entire codebase again.

## 7. Testing and commits

After completing each meaningful phase:

1. Build and test the implementation.
2. Verify the functionality on the actual Wayland environment.
3. Review the code for unnecessary complexity, performance issues, and poor practices.
4. Fix any problems before moving forward.
5. Update project documentation and progress tracking.
6. Commit the completed work with a clear, human-friendly commit message.

Don't make meaningless commits for tiny changes, but keep meaningful milestones properly version-controlled.

## 8. Important rules

- Research before implementation, especially when choosing the technology stack.
- Inspect the locally cloned reference repositories instead of searching for them online.
- Use existing implementations where they genuinely save time and improve quality.
- Don't hallucinate APIs, libraries, or functionality. Verify that the tools and libraries you choose actually support what we need.
- Don't overengineer the architecture.
- Don't sacrifice usability or animations for marginal performance improvements.
- Don't sacrifice performance for unnecessary visual effects.
- Don't implement features outside the scope I've described.
- Don't build the entire bar in one go.
- Don't proceed to the next phase until the current one is working and tested.

**Most importantly, I want this to feel like a project built by a developer who understands the code, not something generated by AI.**

The end result should be a fast, lightweight, visually polished, maintainable, and genuinely useful Wayland status bar that I can confidently open-source and continue developing.

Start with research and stack selection, establish the architecture and implementation pipeline, and then begin with the basic bar layout matching my existing Waybar screenshot. Work incrementally from there.
