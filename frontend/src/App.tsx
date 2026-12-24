import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { LoginPage } from './features/auth/LoginPage';
import { RegisterPage } from './features/auth/RegisterPage';
import { FeedPage } from './features/feed/FeedPage';
import { UserPage } from './features/feed/UserPage';
import { ConnectionsPage } from './features/feed/ConnectionsPage';
import { ProfileSettingsPage } from './features/profile/ProfileSettingsPage';
import { ChatPage } from './features/chat/ChatPage';

function AppRoutes() {
    const location = useLocation();

    // Keying the route tree by navigation mirrors the old multi-page client:
    // every navigation starts with fresh page state and its own stylesheet set.
    return (
        <Routes location={location} key={location.key}>
            <Route path="/" element={<LoginPage />} />
            <Route path="/index.html" element={<LoginPage />} />
            <Route path="/login.html" element={<LoginPage />} />
            <Route path="/register.html" element={<RegisterPage />} />
            <Route path="/chat.html" element={<ChatPage />} />
            <Route path="/feed.html" element={<FeedPage />} />
            <Route path="/user.html" element={<UserPage />} />
            <Route path="/profile.html" element={<ProfileSettingsPage />} />
            <Route path="/followers.html" element={<ConnectionsPage kind="followers" />} />
            <Route path="/following.html" element={<ConnectionsPage kind="following" />} />
            <Route path="*" element={<Navigate to="/login.html" replace />} />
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
