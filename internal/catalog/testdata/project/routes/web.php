<?php
Route::get('/', HomeController::class)->name('home');
Route::post('/', HomeController::class)->name('home.store');
Route::name('admin.')->prefix('admin')->group(function () {
    Route::get('/dashboard', AdminController::class)->name('dashboard');
    Route::match(['GET', 'POST'], 'users', UsersController::class);
    Route::match(['put'], 'users', UsersController::class)->name('users.update');
    Route::any('hook', HookController::class)->name('hook');
});
Route::resource('photos', PhotoController::class)->name('photos');
