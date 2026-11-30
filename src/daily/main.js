import { mountProtected as mount } from '../lib/app-lock/mount.js';
import '../feed/feed.css';
import Daily from './Daily.svelte';

const ROOT_ID = 'daily';

export default mount(Daily, { target: document.getElementById(ROOT_ID) });
