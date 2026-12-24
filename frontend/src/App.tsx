import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { LoginPage } from './features/auth/LoginPage';
import { RegisterPage } from './features/auth/RegisterPage';
import { FeedPage } from './features/feed/FeedPage';
import { UserPage } from './features/feed/UserPage';
import { ConnectionsPage } from './features/feed/ConnectionsPage';
import { ProfileSettingsPage } from './features/profile/ProfileSettingsPage';
import { ChatPage } from './features/chat/ChatPage';

function LegacyRedirect({ to }: { to: string }) {
    const location = useLocation();
    return <Navigate to={`${to}${location.search}${location.hash}`} replace />;
}

function AppRoutes() {
    const location = useLocation();

    // Keying the route tree by navigation mirrors the old multi-page client:
    // every navigation starts with fresh page state and its own stylesheet set.
    return (
        <Routes location={location} key={location.key}>
            <Route path="/" element={<LoginPage />} />
            <Route path="/login" element={<LoginPage />} />
            <Route path="/register" element={<RegisterPage />} />
            <Route path="/chat" element={<ChatPage />} />
            <Route path="/feed" element={<FeedPage />} />
            <Route path="/user" element={<UserPage />} />
            <Route path="/profile" element={<ProfileSettingsPage />} />
            <Route path="/followers" element={<ConnectionsPage kind="followers" />} />
            <Route path="/following" element={<ConnectionsPage kind="following" />} />

            {/* Old static-page URLs stay valid and redirect to clean SPA routes. */}
            <Route path="/index.html" element={<LegacyRedirect to="/" />} />
            <Route path="/login.html" element={<LegacyRedirect to="/login" />} />
            <Route path="/register.html" element={<LegacyRedirect to="/register" />} />
            <Route path="/chat.html" element={<LegacyRedirect to="/chat" />} />
            <Route path="/feed.html" element={<LegacyRedirect to="/feed" />} />
            <Route path="/user.html" element={<LegacyRedirect to="/user" />} />
            <Route path="/profile.html" element={<LegacyRedirect to="/profile" />} />
            <Route path="/followers.html" element={<LegacyRedirect to="/followers" />} />
            <Route path="/following.html" element={<LegacyRedirect to="/following" />} />

            <Route path="*" element={<Navigate to="/login" replace />} />
        </Routes>
    );
}

export function App() {
    return (
        <BrowserRouter>
            <AppRoutes />
        </BrowserRouter>
    );
}
