import { coworkCloudUrl, vmBundleIssueUrl } from "../lib/site";

export const locales = ["en", "vi"] as const;
export type Locale = (typeof locales)[number];

export const localeNames: Record<Locale, string> = { en: "EN", vi: "VI" };
export const htmlLang: Record<Locale, string> = { en: "en", vi: "vi" };

type StatusKey = "installed" | "inUse" | "old" | "notInstalled" | "temp" | "vm";
type Pair = readonly [string, string];
type Link = readonly [label: string, href: string];
type FaqRow = readonly [question: string, answer: string, sources?: readonly Link[]];
type KeyRow = readonly [readonly string[], string];

const pairs = (...rows: Pair[]): Pair[] => rows;
const keyRows = (...rows: KeyRow[]): KeyRow[] => rows;
const faqRows = (...rows: FaqRow[]): FaqRow[] => rows;

const en = {
  metaTitle: "claude-plugin-cache-prune: clean up old Claude Code plugin versions",
  metaDescription:
    "Claude Code keeps every plugin version it has ever installed. This free, open-source tool lists the old ones and deletes the ones you pick. One binary for macOS, Linux and Windows.",
  navLabel: "Main",
  navFeatures: "Features",
  navHow: "How it decides",
  navInstall: "Install",
  navFaq: "FAQ",
  langLabel: "Language",
  toDark: "Switch to dark theme",
  toLight: "Switch to light theme",
  skip: "Skip to content",
  badge: "Unofficial · open source",
  h1: "Clean up old Claude Code plugin versions",
  lead: "Claude Code keeps every plugin version it has ever installed, side by side. claude-plugin-cache-prune lists the old ones and deletes the ones you pick, like npkill for your plugin cache.",
  ctaInstall: "Install",
  ctaGithub: "View on GitHub",
  meta: "One ~3 MB binary · macOS, Linux and Windows · no Node or Python needed",
  termLabel: "Example of the interactive list in a terminal",
  termCaption:
    "The interactive list. Old versions start selected; installed and in-use versions cannot be selected.",
  probEyebrow: "The problem",
  probTitle: "Old versions pile up quietly",
  probBody1:
    "Every plugin update lands in a new folder under cache/<marketplace>/<plugin>/<version>/, and the previous one stays where it is. Claude Code has no command that collects them, and some plugins weigh hundreds of megabytes per version.",
  probBody2:
    "The built-in claude plugin prune does something else: it removes plugins that were installed automatically as dependencies, and leaves old cached versions in place.",
  probFact: "One report on the Claude Code issue tracker measured 4.77 GB of cached plugins.",
  probFactLink: "Read the issue",
  treeLabel: "Example plugin cache with old versions",
  treeCaption: "{count} old versions of one plugin",
  featEyebrow: "Features",
  featTitle: "Careful about what it deletes",
  features: pairs(
    ["Never touches what you use", "The version listed in installed_plugins.json is never offered for deletion."],
    [
      "Knows what is running",
      "A version locked by a live Claude Code process (.in_use/<pid>) is protected unless you pass --force.",
    ],
    [
      "Orders versions correctly",
      "Semver ordering, so 1.10.0 is newer than 1.2.0. Hash versions fall back to modification time.",
    ],
    [
      "Checks again before each delete",
      "Right before removing a folder it re-reads the install list and the lock files, and refuses any path outside the cache.",
    ],
    ["Interactive or scripted", "A keyboard-driven list like npkill, or --dry-run, --yes and --json for scripts."],
    [
      "One file, nothing else to install",
      "A static binary per platform. The installer checks its SHA-256 checksum and asks before it edits your PATH.",
    ],
  ),
  howEyebrow: "How it decides",
  howTitle: "Every version gets a status",
  howLead:
    "The cache layout is cache/<marketplace>/<plugin>/<version>/. Each version folder is classified before anything is suggested.",
  thStatus: "Status",
  thMeaning: "Meaning",
  thDeleted: "Deleted",
  statuses: {
    installed: ["Path listed in plugins/installed_plugins.json", "Never"],
    inUse: ["Locked by a live Claude Code process", "Only with --force"],
    old: ["Any other version of an installed plugin", "Yes, selected by default"],
    notInstalled: ["Newest version of a plugin you removed", "With -u"],
    temp: ["Leftover temp_* clone at the cache root", "If older than 1 hour"],
    vm: ["Claude Desktop's local Cowork VM (vm_bundles), about 10–12 GB", "With -m, or pick it in the list"],
  } satisfies Record<StatusKey, Pair>,
  howNote: "If installed_plugins.json cannot be read, the newest version of every plugin is kept.",
  instEyebrow: "Install",
  instTitle: "One command to install",
  tabUnix: "macOS / Linux",
  noteUnix:
    "Picks the binary for your CPU, verifies its checksum and installs it to ~/.local/bin. If that folder is not on your PATH, it asks before adding it to your shell startup file. Set ADD_TO_PATH=yes or ADD_TO_PATH=no to answer in advance.",
  noteWin:
    "Run it in PowerShell. Installs to %LOCALAPPDATA%\\Programs\\claude-plugin-cache-prune, verifies the checksum and asks before adding that folder to your user PATH.",
  noteBrew: "macOS or Linux with Homebrew. Update with brew upgrade claude-plugin-cache-prune.",
  noteGo: "Needs Go. The binary goes to your Go bin folder, usually ~/go/bin.",
  copy: "Copy",
  copied: "Copied",
  releases: "Or download a binary from the Releases page",
  useEyebrow: "Usage",
  useTitle: "Open the list, pick, delete",
  commands: ["# interactive list", "# print what would be deleted", "# delete every suggested version", "# update to the latest release"],
  optsTitle: "Options",
  keysTitle: "Keys in the interactive list",
  keysNote: "Old versions are selected when the list opens.",
  schedTitle: "Run it on a schedule",
  schedBody:
    "Plugins can update themselves, and every update leaves the previous version behind in the cache. With --yes the tool needs no terminal and deletes only old versions and temp clones, never installed ones or versions a running session holds, so it is safe to run weekly.",
  schedUnix: "macOS / Linux (cron)",
  schedWin: "Windows (Task Scheduler, PowerShell)",
  schedNote: "Both run every Sunday at 03:00 from the default install folder. Change the path if you installed with go install (~/go/bin) or Homebrew (/opt/homebrew/bin on Apple Silicon, /usr/local/bin on Intel Macs, /home/linuxbrew/.linuxbrew/bin on Linux).",
  options: pairs(
    ["-l, --dry-run", "List only, delete nothing"],
    ["-y, --yes", "Delete suggested versions without asking"],
    ["-u, --include-uninstalled", "Also suggest the last version of plugins you removed"],
    ["-m, --include-vm", "Also suggest Claude Desktop's local Cowork VM bundle"],
    ["-f, --force", "Allow deleting versions a running session or VM holds"],
    ["-d, --dir <path>", "Use another cache folder"],
    ["--json", "Print the scan as JSON"],
  ),
  keys: keyRows(
    [["↑", "↓", "j", "k"], "Move"],
    [["PgUp", "PgDn", "Home", "End"], "Jump"],
    [["space"], "Select or unselect a version"],
    [["a", "n"], "Select all suggested, or none"],
    [["enter", "d"], "Delete the selection, after a y/N prompt"],
    [["q", "esc"], "Quit"],
  ),
  faqEyebrow: "FAQ",
  faqTitle: "Questions",
  faqLead: "Something else?",
  faqLeadLink: "Open an issue on GitHub",
  faq: faqRows(
    [
      "Is this the same as claude plugin prune?",
      "No. That built-in command removes plugins that were installed automatically as dependencies. It leaves old cached versions in place, and those are what this tool cleans.",
    ],
    [
      "Can I run it while Claude Code is open?",
      "Yes. A version an open session is using is marked in use and cannot be selected. Use --force only if you know no session needs it any more.",
    ],
    [
      "Does it send any data?",
      "No. The tool reads and deletes folders in your plugin cache. Its only network request asks GitHub for the latest release version, at most once a day and only in a terminal, so cron jobs never make it; set CLAUDE_PLUGIN_CACHE_PRUNE_NO_UPDATE_CHECK=1 to turn it off. The install script, the Homebrew formula and the update command download from GitHub Releases.",
    ],
    [
      "Where does it look?",
      "In $CLAUDE_CONFIG_DIR/plugins/cache, or ~/.claude/plugins/cache when that variable is not set. Pass --dir to point it somewhere else.",
    ],
    [
      "Is it safe to delete the Claude Desktop VM bundle?",
      "For most people, yes. Claude Desktop keeps a local virtual machine for Cowork in vm_bundles (on macOS, ~/Library/Application Support/Claude/vm_bundles), about 10–12 GB. Anthropic's help center now says Cowork runs your tasks in the cloud, and that tasks started on your computer before October 6, 2026 were local sessions. So the bundle only matters for local sessions, and users on the Claude Code issue tracker report deleting it to reclaim the space and Claude Desktop downloading it again when a local session needs it. The tool never selects it by default: pick it in the list or pass --include-vm. A bundle a running VM has open is protected, so quit Claude Desktop first. If your organization still runs Cowork locally, keep it to avoid a re-download.",
      [
        ["Anthropic: Get started with Claude Cowork", coworkCloudUrl],
        ["Claude Code issue #22543: the 10 GB VM bundle", vmBundleIssueUrl],
      ],
    ],
    [
      "Is it made by Anthropic?",
      "No. It is an unofficial, community-made tool and is not affiliated with or endorsed by Anthropic.",
    ],
  ),
  ctaTitle: "Start with a dry run",
  ctaBody:
    "--dry-run lists what would be deleted and touches nothing. The interactive list also asks y/N before every delete.",
  disclaimer: "Unofficial, community-made tool. Not affiliated with or endorsed by Anthropic.",
  license: "MIT license",
  madeBy: "Made by J2TEAM",
  linkReleases: "Releases",
  linkIssues: "Issues",
  faqSources: "Sources:",
};

export type Copy = typeof en;

const vi: Copy = {
  metaTitle: "claude-plugin-cache-prune: dọn các phiên bản plugin cũ của Claude Code",
  metaDescription:
    "Claude Code giữ lại mọi phiên bản plugin từng cài. Công cụ mã nguồn mở miễn phí này liệt kê các bản cũ và xóa những bản bạn chọn. Một file chạy cho macOS, Linux và Windows.",
  navLabel: "Điều hướng chính",
  navFeatures: "Tính năng",
  navHow: "Cách hoạt động",
  navInstall: "Cài đặt",
  navFaq: "Hỏi đáp",
  langLabel: "Ngôn ngữ",
  toDark: "Chuyển sang giao diện tối",
  toLight: "Chuyển sang giao diện sáng",
  skip: "Bỏ qua tới nội dung",
  badge: "Không chính thức · mã nguồn mở",
  h1: "Dọn sạch các phiên bản plugin cũ của Claude Code",
  lead: "Claude Code giữ lại mọi phiên bản plugin từng cài, nằm cạnh nhau. claude-plugin-cache-prune liệt kê các bản cũ và xóa những bản bạn chọn, giống npkill cho thư mục cache plugin.",
  ctaInstall: "Cài đặt",
  ctaGithub: "Xem trên GitHub",
  meta: "Một file chạy ~3 MB · macOS, Linux và Windows · không cần Node hay Python",
  termLabel: "Ví dụ danh sách tương tác trong terminal",
  termCaption: "Danh sách tương tác. Bản cũ được chọn sẵn; bản đang cài và đang dùng không thể chọn.",
  probEyebrow: "Vấn đề",
  probTitle: "Phiên bản cũ âm thầm chất đống",
  probBody1:
    "Mỗi lần cập nhật, plugin được đặt vào một thư mục mới trong cache/<marketplace>/<plugin>/<version>/, còn bản cũ vẫn nằm nguyên đó. Claude Code chưa có lệnh nào dọn chúng, trong khi có plugin nặng hàng trăm MB mỗi phiên bản.",
  probBody2:
    "Lệnh claude plugin prune có sẵn làm việc khác: nó gỡ các plugin được cài tự động làm phụ thuộc, và để nguyên các phiên bản cũ trong cache.",
  probFact: "Một báo cáo trên issue tracker của Claude Code ghi nhận cache plugin chiếm 4,77 GB.",
  probFactLink: "Xem issue",
  treeLabel: "Ví dụ cache plugin có phiên bản cũ",
  treeCaption: "{count} bản cũ của một plugin",
  featEyebrow: "Tính năng",
  featTitle: "Cẩn thận với những gì nó xóa",
  features: pairs(
    ["Không đụng tới bản bạn đang dùng", "Phiên bản ghi trong installed_plugins.json không bao giờ được đề xuất xóa."],
    [
      "Biết bản nào đang chạy",
      "Phiên bản bị khóa bởi một tiến trình Claude Code còn sống (.in_use/<pid>) được bảo vệ, trừ khi bạn dùng --force.",
    ],
    [
      "Sắp xếp phiên bản đúng",
      "So sánh theo semver, nên 1.10.0 mới hơn 1.2.0. Phiên bản dạng hash thì xếp theo thời gian sửa đổi.",
    ],
    [
      "Kiểm tra lại trước mỗi lần xóa",
      "Ngay trước khi xóa một thư mục, công cụ đọc lại danh sách cài đặt và các file khóa, và từ chối mọi đường dẫn nằm ngoài cache.",
    ],
    [
      "Dùng tương tác hoặc trong script",
      "Danh sách điều khiển bằng bàn phím như npkill, hoặc --dry-run, --yes và --json cho script.",
    ],
    [
      "Một file, không cần cài gì thêm",
      "Mỗi nền tảng một file chạy độc lập. Trình cài đặt kiểm tra checksum SHA-256 và hỏi trước khi sửa PATH.",
    ],
  ),
  howEyebrow: "Cách hoạt động",
  howTitle: "Mỗi phiên bản có một trạng thái",
  howLead:
    "Cấu trúc cache là cache/<marketplace>/<plugin>/<version>/. Mỗi thư mục phiên bản được phân loại trước khi có bất kỳ đề xuất nào.",
  thStatus: "Trạng thái",
  thMeaning: "Ý nghĩa",
  thDeleted: "Có xóa không",
  statuses: {
    installed: ["Đường dẫn có trong plugins/installed_plugins.json", "Không bao giờ"],
    inUse: ["Bị khóa bởi một tiến trình Claude Code đang chạy", "Chỉ khi có --force"],
    old: ["Mọi phiên bản khác của plugin đang cài", "Có, được chọn sẵn"],
    notInstalled: ["Bản mới nhất của plugin bạn đã gỡ", "Khi dùng -u"],
    temp: ["Thư mục clone temp_* còn sót ở gốc cache", "Nếu cũ hơn 1 giờ"],
    vm: ["Máy ảo Cowork cục bộ của Claude Desktop (vm_bundles), khoảng 10–12 GB", "Khi dùng -m, hoặc tự chọn trong danh sách"],
  },
  howNote: "Nếu không đọc được installed_plugins.json, bản mới nhất của mọi plugin sẽ được giữ lại.",
  instEyebrow: "Cài đặt",
  instTitle: "Cài bằng một dòng lệnh",
  tabUnix: "macOS / Linux",
  noteUnix:
    "Script chọn file phù hợp với CPU, kiểm tra checksum và cài vào ~/.local/bin. Nếu thư mục đó chưa có trong PATH, script sẽ hỏi trước khi thêm vào file khởi động của shell. Đặt ADD_TO_PATH=yes hoặc ADD_TO_PATH=no để trả lời trước.",
  noteWin:
    "Chạy trong PowerShell. Cài vào %LOCALAPPDATA%\\Programs\\claude-plugin-cache-prune, kiểm tra checksum và hỏi trước khi thêm thư mục đó vào PATH của người dùng.",
  noteBrew: "macOS hoặc Linux đã có Homebrew. Cập nhật bằng brew upgrade claude-plugin-cache-prune.",
  noteGo: "Cần cài Go. File chạy nằm trong thư mục bin của Go, thường là ~/go/bin.",
  copy: "Sao chép",
  copied: "Đã sao chép",
  releases: "Hoặc tải file chạy từ trang Releases",
  useEyebrow: "Cách dùng",
  useTitle: "Mở danh sách, chọn, xóa",
  commands: ["# danh sách tương tác", "# in ra những gì sẽ bị xóa", "# xóa mọi bản được đề xuất", "# cập nhật lên bản mới nhất"],
  optsTitle: "Tùy chọn",
  keysTitle: "Phím trong danh sách tương tác",
  keysNote: "Các bản cũ được chọn sẵn khi danh sách mở ra.",
  schedTitle: "Chạy định kỳ",
  schedBody:
    "Plugin có thể tự cập nhật, mỗi lần cập nhật lại để lại bản cũ trong cache. Với --yes, công cụ chạy được không cần terminal và chỉ xóa bản cũ cùng bản clone tạm, không đụng bản đang cài hay bản một phiên đang chạy giữ, nên có thể yên tâm chạy hằng tuần.",
  schedUnix: "macOS / Linux (cron)",
  schedWin: "Windows (Task Scheduler, PowerShell)",
  schedNote: "Cả hai chạy lúc 03:00 mỗi Chủ nhật, từ thư mục cài mặc định. Nếu cài bằng go install thì đổi đường dẫn thành ~/go/bin, bằng Homebrew thì /opt/homebrew/bin (Mac Apple Silicon), /usr/local/bin (Mac Intel) hoặc /home/linuxbrew/.linuxbrew/bin (Linux).",
  options: pairs(
    ["-l, --dry-run", "Chỉ liệt kê, không xóa gì"],
    ["-y, --yes", "Xóa các bản được đề xuất mà không hỏi"],
    ["-u, --include-uninstalled", "Đề xuất cả bản cuối của plugin bạn đã gỡ"],
    ["-m, --include-vm", "Đề xuất cả bundle máy ảo Cowork cục bộ của Claude Desktop"],
    ["-f, --force", "Cho phép xóa bản mà một phiên hoặc máy ảo đang chạy giữ"],
    ["-d, --dir <path>", "Dùng thư mục cache khác"],
    ["--json", "In kết quả quét dạng JSON"],
  ),
  keys: keyRows(
    [["↑", "↓", "j", "k"], "Di chuyển"],
    [["PgUp", "PgDn", "Home", "End"], "Nhảy trang, về đầu hoặc cuối"],
    [["space"], "Chọn hoặc bỏ chọn một phiên bản"],
    [["a", "n"], "Chọn mọi bản được đề xuất, hoặc bỏ hết"],
    [["enter", "d"], "Xóa phần đã chọn, sau khi hỏi y/N"],
    [["q", "esc"], "Thoát"],
  ),
  faqEyebrow: "Hỏi đáp",
  faqTitle: "Câu hỏi thường gặp",
  faqLead: "Còn thắc mắc khác?",
  faqLeadLink: "Mở issue trên GitHub",
  faq: faqRows(
    [
      "Công cụ này có giống claude plugin prune không?",
      "Không. Lệnh có sẵn đó gỡ các plugin được cài tự động làm phụ thuộc. Nó để nguyên các phiên bản cũ trong cache, và đó chính là thứ công cụ này dọn.",
    ],
    [
      "Có chạy được khi Claude Code đang mở không?",
      "Được. Bản mà một phiên đang mở sử dụng được đánh dấu in use và không thể chọn. Chỉ dùng --force khi bạn chắc không phiên nào cần nó nữa.",
    ],
    [
      "Công cụ có gửi dữ liệu đi đâu không?",
      "Không. Công cụ chỉ đọc và xóa thư mục trong cache plugin. Request mạng duy nhất là hỏi GitHub phiên bản mới nhất, tối đa mỗi ngày một lần và chỉ khi chạy trong terminal, nên cron không bao giờ gửi; đặt CLAUDE_PLUGIN_CACHE_PRUNE_NO_UPDATE_CHECK=1 để tắt. Script cài đặt, formula Homebrew và lệnh update tải file từ GitHub Releases.",
    ],
    [
      "Công cụ quét ở đâu?",
      "Trong $CLAUDE_CONFIG_DIR/plugins/cache, hoặc ~/.claude/plugins/cache nếu biến đó chưa đặt. Dùng --dir để trỏ tới chỗ khác.",
    ],
    [
      "Xóa bundle máy ảo của Claude Desktop có an toàn không?",
      "Với đa số người dùng thì có. Claude Desktop giữ một máy ảo cục bộ cho Cowork trong vm_bundles (trên macOS là ~/Library/Application Support/Claude/vm_bundles), khoảng 10–12 GB. Trang trợ giúp của Anthropic giờ ghi rằng Cowork chạy tác vụ trên cloud, và các tác vụ bắt đầu trên máy bạn trước ngày 6/10/2026 là phiên cục bộ. Vì vậy bundle chỉ cần cho phiên cục bộ. Người dùng trên issue tracker của Claude Code cho biết họ đã xóa nó để lấy lại dung lượng, và Claude Desktop tự tải lại khi một phiên cục bộ cần đến. Công cụ không bao giờ chọn sẵn nó: hãy tự chọn trong danh sách hoặc dùng --include-vm. Bundle mà máy ảo đang chạy mở sẽ được bảo vệ, nên hãy thoát Claude Desktop trước. Nếu tổ chức của bạn vẫn chạy Cowork cục bộ, hãy giữ lại để khỏi phải tải lại.",
      [
        ["Anthropic: Get started with Claude Cowork", coworkCloudUrl],
        ["Issue #22543 của Claude Code: bundle máy ảo 10 GB", vmBundleIssueUrl],
      ],
    ],
    [
      "Đây có phải sản phẩm của Anthropic không?",
      "Không. Đây là công cụ không chính thức do cộng đồng làm, không liên kết với Anthropic và không được Anthropic bảo trợ.",
    ],
  ),
  ctaTitle: "Bắt đầu bằng một lần chạy thử",
  ctaBody:
    "--dry-run liệt kê những gì sẽ bị xóa và không đụng vào gì cả. Danh sách tương tác cũng hỏi y/N trước mỗi lần xóa.",
  disclaimer: "Công cụ không chính thức do cộng đồng làm. Không liên kết với Anthropic và không được Anthropic bảo trợ.",
  license: "Giấy phép MIT",
  madeBy: "Làm bởi J2TEAM",
  linkReleases: "Releases",
  linkIssues: "Issues",
  faqSources: "Nguồn:",
};

export const copy: Record<Locale, Copy> = { en, vi };
