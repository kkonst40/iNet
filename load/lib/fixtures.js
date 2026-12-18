// Бинарные фикстуры читаются один раз в init-контексте. Пути в open()
// разрешаются относительно файла модуля (load/lib -> load/fixtures).
export const photoBinary = open('../fixtures/photo.png', 'b');
export const avatarBinary = open('../fixtures/avatar.jpg', 'b');
