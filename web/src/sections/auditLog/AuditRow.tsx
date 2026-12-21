import { Link } from 'react-router-dom';
import React, { useState } from 'react';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Button from '@mui/material/Button';
import TableRow from '@mui/material/TableRow';
import TableCell from '@mui/material/TableCell';

import type { AuditEntry } from 'src/hooks/auditLog/useAuditLog.ts';

import formatTime from 'src/utils/formatTime.ts';

const ACTIONS: Record<string, string> = {
  'auth.login': 'Sign in',
  'auth.logout': 'Sign out',
  'salt.run': 'Run Salt command',
  'salt.login': 'Connect to Salt',
  'key.accept': 'Accept minion key',
  'key.reject': 'Reject minion key',
  'key.delete': 'Delete minion key',
  'key.write': 'Write minion key',
  'key.run': 'Run key command',
  'playbook.create': 'Create playbook',
  'playbook.import': 'Import playbook',
  'playbook.update': 'Change playbook',
  'playbook.delete': 'Delete playbook',
  'playbook.follow': 'Follow Git repository',
  'playbook.unfollow': 'Stop following Git repository',
  'playbook.sync': 'Update playbook from Git',
  'playbook.run': 'Run playbook',
  'playbook.stop': 'Stop playbook',
  'saved_job.create': 'Create saved job',
  'saved_job.update': 'Change saved job',
  'saved_job.delete': 'Delete saved job',
  'import.run': 'Import file',
  'inventory.create': 'Create inventory',
  'inventory.import': 'Read devices from Git',
  'inventory.follow': 'Make inventory follow a source',
  'inventory.lookup': 'Run inventory plugin',
  'inventory.unfollow': 'Stop following Git repository',
  'inventory.sync': 'Update devices from Git',
  'inventory.test': 'Test devices',
  'inventory.update': 'Change inventory',
  'inventory.delete': 'Delete inventory',
  'rollout.run': 'Start rollout',
  'rollout.step': 'Run rollout step',
  'rollout.stop': 'Stop rollout',
  'rollout.approve': 'Approve rollout step',
  'schedule.create': 'Create schedule',
  'schedule.update': 'Change schedule',
  'schedule.delete': 'Delete schedule',
  'schedule.run': 'Run scheduled job',
  'notification.test': 'Test notification',
  'token.create': 'Create API token',
  'token.delete': 'Revoke API token',
  'credential.create': 'Store credential',
  'credential.update': 'Change credential',
  'credential.delete': 'Delete credential',
  'team.create': 'Create team',
  'team.update': 'Change team',
  'team.delete': 'Delete team',
  'team.add_member': 'Add team member',
  'team.remove_member': 'Remove team member',
  'cache.create': 'Write Salt cache',
  'cache.delete': 'Delete Salt cache',
  'other.change': 'Other change',
};

const Result: React.FC<{ status: number }> = ({ status }) => {
  if (status === 0) return <Chip size="small" color="warning" label="Not finished" />;
  if (status < 400) return <Chip size="small" color="success" label="OK" />;
  return <Chip size="small" color="error" label={status === 403 ? 'Denied' : 'Failed'} />;
};

const AuditRow: React.FC<{ entry: AuditEntry }> = ({ entry }) => {
  const [open, setOpen] = useState(false);
  const { details } = entry;
  const facts: [string, React.ReactNode][] = [
    ['Reason', details.reason],
    ['Sign-in method', details.method],
    [
      'Jobs',
      details.jids?.map((jid) => (
        <Link key={jid} to={`/job/${jid}`} style={{ marginRight: 8 }}>
          {jid}
        </Link>
      )),
    ],
    ['Request', details.request],
    ['HTTP status', entry.status || 'No response yet'],
    ['Forwarded for (can be faked)', details.forwarded_for],
    ['Browser', entry.user_agent],
  ];

  return (
    <>
      <TableRow hover>
        <TableCell sx={{ whiteSpace: 'nowrap' }}>{formatTime(entry.time)}</TableCell>
        <TableCell sx={{ overflowWrap: 'anywhere' }}>
          {entry.username}
          {!entry.known && ' (not verified)'}
        </TableCell>
        <TableCell>{ACTIONS[entry.action] ?? entry.action}</TableCell>
        <TableCell sx={{ overflowWrap: 'anywhere' }}>
          {entry.action.startsWith('auth.') ? details.reason : entry.summary}
        </TableCell>
        <TableCell>
          <Result status={entry.status} />
        </TableCell>
        <TableCell>{entry.client_ip}</TableCell>
        <TableCell>
          <Button size="small" aria-expanded={open} onClick={() => setOpen(!open)}>
            Details
          </Button>
        </TableCell>
      </TableRow>
      {open && (
        <TableRow>
          <TableCell colSpan={7} sx={{ bgcolor: 'action.hover', overflowWrap: 'anywhere' }}>
            {facts
              .filter(([, value]) => value)
              .map(([name, value]) => (
                <div key={name}>
                  <b>{name}:</b> {value}
                </div>
              ))}
            {details.commands?.map((command, index) => (
              <Box key={index} sx={{ mt: 1, fontFamily: 'monospace', whiteSpace: 'pre-wrap' }}>
                {command.client} {command.function}
                {command.target && ` on ${command.target} (${command.target_type || 'glob'})`}
                {command.arguments && `\n${command.arguments}`}
              </Box>
            ))}
          </TableCell>
        </TableRow>
      )}
    </>
  );
};

export default AuditRow;
