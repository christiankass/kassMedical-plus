import { mount } from 'svelte';
// Polices intégrées à l'application : elles s'affichent même sans internet.
import '@fontsource/fraunces/latin-600.css';
import '@fontsource/source-sans-3/latin-400.css';
import '@fontsource/source-sans-3/latin-600.css';
import '@fontsource/source-sans-3/latin-700.css';
import '@fontsource/ibm-plex-mono/latin-400.css';
import './app.css';
import App from './App.svelte';

mount(App, { target: document.getElementById('app') });
