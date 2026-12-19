<?php
Route::get('/', HomeController::class)->name('home');
Route::name('admin.')->prefix('admin')->group(function () {
    Route::get('/dashboard', AdminController::class)->name('dashboard');
    Route::match(['GET', 'POST'], 'users', UsersController::class);
});
