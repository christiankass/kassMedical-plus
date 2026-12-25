import { mount } from 'svelte';
// Polices intégrées à l'application : elles s'affichent même sans internet.
import '@fontsource/ubuntu/latin-300.css';
import '@fontsource/ubuntu/latin-400.css';
import '@fontsource/ubuntu/latin-500.css';
import '@fontsource/ubuntu/latin-700.css';
import '@fontsource/ubuntu-mono/latin-400.css';
import '@fontsource/ubuntu-mono/latin-700.css';
import './styles/index.css';
import App from './App.svelte';

mount(App, { target: document.getElementById('app') });
