import devices from 'src/help/devices.md?raw';
import fromTower from 'src/help/from-tower.md?raw';
import scheduling from 'src/help/scheduling.md?raw';
import credentials from 'src/help/credentials.md?raw';
import permissions from 'src/help/permissions.md?raw';
import gettingStarted from 'src/help/getting-started.md?raw';
import statesAndPillar from 'src/help/states-and-pillar.md?raw';

export interface Guide {
  /** Its address below /help. */
  id: string;
  title: string;
  about: string;
  text: string;
}

export const guides: Guide[] = [
  {
    id: 'getting-started',
    title: 'Getting started',
    about: 'Run a command, save it, schedule it',
    text: gettingStarted,
  },
  {
    id: 'scheduling',
    title: 'Scheduling',
    about: 'Playbooks, Salt and salt-run at set times',
    text: scheduling,
  },
  {
    id: 'states-and-pillar',
    title: 'States and pillar',
    about: 'See what Salt has, and write your own',
    text: statesAndPillar,
  },
  {
    id: 'from-tower',
    title: 'Coming from Tower',
    about: 'What is called what, and how to move',
    text: fromTower,
  },
  {
    id: 'devices',
    title: 'Devices without Salt',
    about: 'Runners, Raspberry Pis, boards',
    text: devices,
  },
  {
    id: 'credentials',
    title: 'Credentials',
    about: 'Secrets for playbooks, and kinds of your own',
    text: credentials,
  },
  {
    id: 'permissions',
    title: 'Permissions',
    about: 'Why something is missing or refused',
    text: permissions,
  },
];

/** The anchor of a heading, made the way GitHub does. */
export const anchorOf = (heading: string) =>
  heading
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .trim()
    .replace(/\s/g, '-');
