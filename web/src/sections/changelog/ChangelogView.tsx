import { useEffect } from 'react';
import remarkGfm from 'remark-gfm';
import Markdown from 'react-markdown';
import { useLocation } from 'react-router-dom';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Link from '@mui/material/Link';
import Alert from '@mui/material/Alert';
import Paper from '@mui/material/Paper';
import Stack from '@mui/material/Stack';
import Divider from '@mui/material/Divider';
import Typography from '@mui/material/Typography';
import CircularProgress from '@mui/material/CircularProgress';

import { errorMessage } from 'src/utils/errorMessage.ts';

import { useChangelog, type Release } from 'src/api/changelog.ts';

import { components as helpComponents } from 'src/sections/help/markdown.tsx';

const components = {
  ...helpComponents,
  h3: ({ children }: { children?: React.ReactNode }) => (
    <Typography variant="subtitle1" component="h3" sx={{ mt: 2, mb: 0.5, fontWeight: 600 }}>
      {children}
    </Typography>
  ),
  ul: ({ children }: { children?: React.ReactNode }) => (
    <Box component="ul" sx={{ my: 0.5, pl: 3 }}>
      {children}
    </Box>
  ),
};

const ReleaseNotes = ({ release, label }: { release: Release; label?: string }) => (
  <Box component="section" id={`v${release.version}`} sx={{ scrollMarginTop: 96, py: 2 }}>
    <Stack direction="row" spacing={1.5} sx={{ alignItems: 'baseline', flexWrap: 'wrap' }}>
      <Typography variant="h6" component="h2">
        {release.version}
      </Typography>
      {release.date && (
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>
          {release.date}
        </Typography>
      )}
      {label && <Chip size="small" label={label} color="primary" variant="outlined" />}
    </Stack>
    <Markdown remarkPlugins={[remarkGfm]} components={components}>
      {release.notes}
    </Markdown>
  </Box>
);

/** Shows what changed in each release, starting with the releases newer than the running one. */
export default function ChangelogView() {
  const { data, isPending, error } = useChangelog();
  const { hash } = useLocation();

  useEffect(() => {
    if (!data || !hash) return;
    document.getElementById(decodeURIComponent(hash.slice(1)))?.scrollIntoView();
  }, [data, hash]);

  if (isPending) return <CircularProgress />;
  if (error)
    return <Alert severity="error">Failed to load the changelog: {errorMessage(error)}</Alert>;

  const newer = data.update?.releases ?? [];
  return (
    <Paper sx={{ p: 3, maxWidth: 860, width: 1 }}>
      <Typography variant="h4" component="h1" sx={{ mb: 1 }}>
        Changelog
      </Typography>
      <Typography sx={{ color: 'text.secondary', mb: 2 }}>
        {data.running
          ? `This server runs Agartha ${data.running}.`
          : 'This is a development build.'}
      </Typography>

      {data.update && (
        <Box id="new" sx={{ scrollMarginTop: 96 }}>
          <Alert severity="info" sx={{ mb: 1 }}>
            Agartha {data.update.version} is out.{' '}
            <Link href={data.update.url} target="_blank" rel="noopener noreferrer">
              See the release on GitHub
            </Link>
            .
          </Alert>
          {newer.length > 0 ? (
            newer.map((release) => (
              <ReleaseNotes key={release.version} release={release} label="New" />
            ))
          ) : (
            <Typography sx={{ color: 'text.secondary', my: 2 }}>
              What changed since {data.running} couldn&apos;t be read from GitHub.
            </Typography>
          )}
          <Divider sx={{ my: 2 }} />
        </Box>
      )}

      {data.releases.map((release) => (
        <ReleaseNotes
          key={release.version}
          release={release}
          label={release.version === data.running ? 'Running' : undefined}
        />
      ))}
      <Typography variant="body2" sx={{ color: 'text.secondary', mt: 2 }}>
        Older releases are in the project&apos;s Git history.
      </Typography>
    </Paper>
  );
}
