// Shared by every page: guest progress merge after sign-in.
import { mergeGuestIfAny } from './progress';

const signedIn = !!document.querySelector('.bar .who');
void mergeGuestIfAny(signedIn).then((merged) => {
	if (merged) location.reload();
}).catch(() => {});
