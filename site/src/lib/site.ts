export const repo = "J2TEAM/claude-plugin-cache-prune";
const [owner = repo, name] = repo.split("/");
export const binName = name ?? repo;
export const repoUrl = `https://github.com/${repo}`;
export const releasesUrl = `${repoUrl}/releases`;
export const latestReleaseUrl = `${releasesUrl}/latest`;
export const issuesUrl = `${repoUrl}/issues`;
export const rawUrl = `https://raw.githubusercontent.com/${repo}/main`;
// Homebrew tap (github.com/<owner>/homebrew-tap), updated by the release workflow.
export const homebrewTap = `${owner.toLowerCase()}/tap`;
export const cacheIssueUrl = "https://github.com/anthropics/claude-code/issues/81217";
// Sources for why Claude Desktop's local Cowork VM bundle is safe to delete.
export const coworkCloudUrl = "https://support.claude.com/en/articles/13345190-get-started-with-claude-cowork";
export const vmBundleIssueUrl = "https://github.com/anthropics/claude-code/issues/22543";

export const installCommands = {
  unix: { prompt: "$", cmd: `curl -fsSL ${rawUrl}/install.sh | sh` },
  brew: { prompt: "$", cmd: `brew install ${homebrewTap}/${binName}` },
  win: { prompt: "PS>", cmd: `irm ${rawUrl}/install.ps1 | iex` },
  go: { prompt: "$", cmd: `go install github.com/${repo}@latest` },
} as const;

export type InstallTab = keyof typeof installCommands;

// Weekly cleanup (Sunday 03:00) at the paths the install scripts use.
export const scheduleCommands = {
  unix: {
    prompt: "$",
    cmd: `(crontab -l 2>/dev/null; echo '0 3 * * 0 $HOME/.local/bin/${binName} --yes') | crontab -`,
  },
  win: {
    prompt: "PS>",
    cmd: `Register-ScheduledTask -TaskName ${binName} -Action (New-ScheduledTaskAction -Execute "$env:LOCALAPPDATA\\Programs\\${binName}\\${binName}.exe" -Argument '--yes') -Trigger (New-ScheduledTaskTrigger -Weekly -DaysOfWeek Sunday -At 3am)`,
  },
} as const;
