import { mountProtected as mount } from '../lib/app-lock/mount.js';
import '../feed/feed.css';
import Strats from './Strats.svelte';

const ROOT_ID = 'strats';

export default mount(Strats, { target: document.getElementById(ROOT_ID) });
