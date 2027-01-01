import React from 'react';

import Box from '@mui/material/Box';
import Alert from '@mui/material/Alert';
import Button from '@mui/material/Button';
import AlertTitle from '@mui/material/AlertTitle';

/**
 * How browsers say that they couldn’t load a part of Agartha. Each version has files of its own, so a
 * tab from before an update asks for files that are gone.
 */
const LOADING =
  /dynamically imported module|importing a module script failed|unable to preload|valid javascript mime type/i;

interface ErrorBoundaryProps {
  children: React.ReactNode;
  /** Another value, such as the address of the next page, tries again. */
  resetKey?: string;
}

interface ErrorBoundaryState {
  failed: boolean;
  message: string;
  resetKey?: string;
}

/** Shows what went wrong in place of its children if they crash. Without it, all of Agartha is blank. */
class ErrorBoundary extends React.Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = { failed: false, message: '', resetKey: props.resetKey };
  }

  static getDerivedStateFromError(error: unknown): Partial<ErrorBoundaryState> {
    return { failed: true, message: error instanceof Error ? error.message : String(error) };
  }

  static getDerivedStateFromProps(
    { resetKey }: ErrorBoundaryProps,
    state: ErrorBoundaryState
  ): Partial<ErrorBoundaryState> | null {
    return resetKey === state.resetKey ? null : { failed: false, message: '', resetKey };
  }

  render() {
    const { failed, message } = this.state;
    if (!failed) return this.props.children;
    const outdated = LOADING.test(message);
    return (
      <Box sx={{ p: 2 }}>
        <Alert
          severity={outdated ? 'info' : 'error'}
          action={
            <Button color="inherit" onClick={() => window.location.reload()}>
              Reload
            </Button>
          }
        >
          <AlertTitle>
            {outdated ? 'This page couldn’t be loaded' : 'Something went wrong on this page'}
          </AlertTitle>
          {outdated ? (
            'Agartha may have been updated since you opened it. Reload to get the current version.'
          ) : (
            <>
              Reload to try again. If it keeps happening, report it with this message:
              <Box component="code" sx={{ display: 'block', mt: 1, overflowWrap: 'anywhere' }}>
                {message}
              </Box>
            </>
          )}
        </Alert>
      </Box>
    );
  }
}

export default ErrorBoundary;
