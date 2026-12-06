import { InfoModal } from "@/InfoModal";
import { apiRequest } from "@/common/api";
import { ConfigEditor } from "@/config/ConfigEditor";
import { LogStream } from "@/logs/LogStream";
import { ActionIcon, Button, Code, CopyButton, Divider, Flex, Popover, Stack, Text, Title, Tooltip, useComputedColorScheme, useMantineColorScheme } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconBrandGithub, IconCheck, IconCopy, IconExternalLink, IconGitMerge, IconInfoCircle, IconMoon, IconSun } from "@tabler/icons-react";
import { useQuery } from "@tanstack/react-query";

const UPSTREAM_REBASE_GUIDE = `# 1. Pull latest upstream DRPP changes and replay your ABS commits on top
git fetch upstream
git rebase upstream/main

# 2. Push your updated fork to GitHub
git push --force-with-lease origin main

# 3. Rebuild Web UI + Go binary (PowerShell)
cd web
npm ci
$env:APP_VERSION="3.4.0-abs"; npm run build
mkdir dist\\static -Force | Out-Null
copy ..\\NOTICE.md, ..\\README.md, ..\\LICENSE, ..\\COPYRIGHT dist\\static\\
cd ..
$env:GOEXPERIMENT="jsonv2"; $env:CGO_ENABLED="0"
go build -ldflags "-s -w -X main.version=3.4.0-abs -H windowsgui" -o out\\drpp-abs.exe ./server/main`;

// TODO: Responsive design for smaller screens
export function App() {
	return (
		<Flex direction="column" h="100vh">
			<Header />
			<Divider />
			<Flex flex="1" style={{ overflowY: "hidden" }}>
				<ConfigEditor />
				<Divider orientation="vertical" />
				<LogStream />
			</Flex>
		</Flex>
	);
}

async function getLatestRelease() {
	return await apiRequest<{ tag_name: string }>("GET", "https://api.github.com/repos/phin05/discord-rich-presence-plex/releases/latest");
}

function Header() {
	const { setColorScheme } = useMantineColorScheme();
	const currentColorScheme = useComputedColorScheme();
	const [infoOpened, { open: openInfo, close: closeInfo }] = useDisclosure(false);
	const latestRelease = useQuery({
		queryKey: ["latestRelease"],
		meta: { errorTitle: "Failed to fetch latest upstream release info from GitHub" },
		queryFn: getLatestRelease,
		enabled: false,
	});

	const upstreamBaseVersion = APP_VERSION.split("-")[0];
	const hasUpstreamUpdate = Boolean(latestRelease.data && `v${upstreamBaseVersion}` !== latestRelease.data.tag_name);

	return (
		<Flex align="center" gap="md" justify="space-between" p="md">
			<Flex align="center" gap="md" wrap="wrap">
				<Title order={3}>Discord Rich Presence for Plex (DRPP)</Title>
				<>
					<Divider orientation="vertical" />
					<Text>
						Version: v{APP_VERSION}
						{latestRelease.data && ` (Upstream: ${latestRelease.data.tag_name})`}
					</Text>
					{latestRelease.data ? (
						hasUpstreamUpdate ? (
							<Tooltip label="Upstream DRPP has a newer release — rebase your fork instead of downloading stock DRPP so you keep Audiobookshelf support." maw={320} multiline position="bottom">
								<Button color="orange" component="a" href="https://github.com/phin05/discord-rich-presence-plex/releases/latest" rel="noopener noreferrer" rightSection={<IconExternalLink size={16} />} target="_blank" variant="light">
									Upstream Update ({latestRelease.data.tag_name})
								</Button>
							</Tooltip>
						) : (
							<Text c="green" fw={500} size="sm">
								Up to date with upstream
							</Text>
						)
					) : (
						<Tooltip label="Checks phin05/discord-rich-presence-plex for newer upstream releases to rebase onto." position="bottom">
							<Button
								color="blue"
								loading={latestRelease.isFetching}
								onClick={() => {
									void latestRelease.refetch();
								}}
								variant="light"
							>
								Check Upstream DRPP
							</Button>
						</Tooltip>
					)}
					<Popover position="bottom-start" shadow="md" width={520} withArrow>
						<Popover.Target>
							<Tooltip label="How to pull upstream DRPP updates & rebuild your fork" position="bottom">
								<ActionIcon aria-label="Fork update guide" size="lg" variant="light">
									<IconGitMerge size={18} />
								</ActionIcon>
							</Tooltip>
						</Popover.Target>
						<Popover.Dropdown>
							<Stack gap="xs">
								<Flex align="center" justify="space-between">
									<Text fw={600} size="sm">
										Pulling Upstream DRPP Updates
									</Text>
									<CopyButton value={UPSTREAM_REBASE_GUIDE}>
										{({ copied, copy }) => (
											<Button color={copied ? "teal" : "blue"} leftSection={copied ? <IconCheck size={14} /> : <IconCopy size={14} />} onClick={copy} size="xs" variant="light">
												{copied ? "Copied" : "Copy Steps"}
											</Button>
										)}
									</CopyButton>
								</Flex>
								<Text c="dimmed" size="xs">
									Quit DRPP first, run these commands in your fork folder, then bump the version string (e.g. 3.5.0-abs) to match the new upstream tag. If git rebase reports a conflict, run <Code>git rebase --abort</Code> to safely cancel.
								</Text>
								<Code block style={{ fontSize: 11, whiteSpace: "pre" }}>
									{UPSTREAM_REBASE_GUIDE}
								</Code>
							</Stack>
						</Popover.Dropdown>
					</Popover>
				</>
			</Flex>
			<Flex gap="md">
				<Tooltip label={`${currentColorScheme === "light" ? "Dark" : "Light"} Mode`} position="bottom">
					<ActionIcon
						onClick={() => {
							setColorScheme(currentColorScheme === "light" ? "dark" : "light");
						}}
						size="xl"
						variant="default"
					>
						{currentColorScheme === "light" ? <IconMoon size={24} /> : <IconSun size={24} />}
					</ActionIcon>
				</Tooltip>
				<Tooltip label="Upstream GitHub" position="bottom">
					<ActionIcon component="a" href="https://github.com/phin05/discord-rich-presence-plex" rel="noopener noreferrer" size="xl" target="_blank" variant="default">
						<IconBrandGithub size={24} />
					</ActionIcon>
				</Tooltip>
				<Tooltip label="Info" position="bottom">
					<ActionIcon onClick={openInfo} size="xl" variant="default">
						<IconInfoCircle size={24} />
					</ActionIcon>
				</Tooltip>
				<InfoModal onClose={closeInfo} opened={infoOpened} />
			</Flex>
		</Flex>
	);
}
