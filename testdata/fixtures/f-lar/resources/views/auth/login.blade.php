@extends('layouts.app')
@section('title', 'Iniciar sesión')
@section('content')
<h1>Iniciar sesión</h1>
<form method="POST" action="/login">
    @csrf
    <label for="email">Correo</label>
    <input id="email" name="email" type="email" value="{{ old('email') }}" required>
    <label for="password">Contraseña</label>
    <input id="password" name="password" type="password" required>
    @error('email')<p role="alert">{{ $message }}</p>@enderror
    <button type="submit">Iniciar sesión</button>
</form>
@endsection
